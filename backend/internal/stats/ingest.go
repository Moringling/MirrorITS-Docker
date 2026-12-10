package stats

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/url"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"

	"hub.itstudio.club/backend/internal/store"
)

// accessEntry mirrors the JSON fields emitted by the mirror_json log format.
type accessEntry struct {
	Time   string `json:"time"`
	Host   string `json:"host"`
	Method string `json:"method"`
	URI    string `json:"uri"`
	Status int    `json:"status"`
}

type Result struct {
	Lines    int
	Requests int
	Skipped  int
	Offset   int64
}

type statKey struct {
	Repository string
	Reference  string
	Date       string
}

var manifestPathPattern = regexp.MustCompile(`^/v2/(.+)/manifests/([^/]+)$`)
var digestReferencePattern = regexp.MustCompile(`^(?:sha256|sha512)[:-][a-f0-9]{32,}$`)

// Run periodically imports new access-log lines into the database. A first
// pass runs immediately so a restart does not have to wait for the interval.
func Run(ctx context.Context, db *sql.DB, path string, interval time.Duration, resolveSource func(string) string) {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	log.Printf("stats: polling %s every %s", path, interval)
	ingest := func() {
		result, err := IngestFile(ctx, db, path, resolveSource)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("stats: ingest %s: %v", path, err)
			}
			return
		}
		if result.Requests > 0 {
			log.Printf("stats: imported %d requests from %s (offset %d)", result.Requests, path, result.Offset)
		}
	}
	ingest()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ingest()
		}
	}
}

// IngestFile reads complete new lines from the log and stores aggregated
// per-image/per-tag counters. A partial final line is left for the next run.
func IngestFile(ctx context.Context, db *sql.DB, path string, resolveSource func(string) string) (Result, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return Result{}, err
	}
	cursor, hasCursor, err := store.GetAccessLogCursor(ctx, db, path)
	if err != nil {
		return Result{}, err
	}

	counts := make(map[statKey]*store.ImageRequestCount)
	var result Result
	offset := int64(0)
	inode := fileInode(info)

	if hasCursor {
		if cursor.Inode == 0 || cursor.Inode == inode {
			if info.Size() >= cursor.Offset {
				offset = cursor.Offset
			}
		}
		if cursor.Inode != 0 && cursor.Inode != inode {
			// The active log was rotated. Import the unread tail of the
			// previous file when logrotate left an uncompressed .1 copy.
			if oldInfo, statErr := os.Stat(path + ".1"); statErr == nil &&
				(oldInfo.Size() >= cursor.Offset) &&
				(cursor.Inode == 0 || fileInode(oldInfo) == cursor.Inode) {
				consumed, lines, skipped, parseErr := parseFile(ctx, path+".1", cursor.Offset, counts, resolveSource)
				if parseErr != nil {
					return result, parseErr
				}
				result.Lines += lines
				result.Skipped += skipped
				_ = consumed
			}
			offset = 0
		} else if info.Size() < cursor.Offset {
			// The file was truncated (for example copytruncate).
			offset = 0
		}
	}

	consumed, lines, skipped, err := parseReader(ctx, f, offset, counts, resolveSource)
	if err != nil {
		return result, err
	}
	result.Lines += lines
	result.Skipped += skipped
	result.Offset = consumed

	items := make([]store.ImageRequestCount, 0, len(counts))
	for _, item := range counts {
		items = append(items, *item)
		result.Requests += int(item.Count)
	}

	if err := store.RecordImageRequestStats(ctx, db, items, store.AccessLogCursor{
		Path:   path,
		Inode:  inode,
		Offset: consumed,
	}); err != nil {
		return result, err
	}
	return result, nil
}

func parseFile(ctx context.Context, path string, offset int64, counts map[statKey]*store.ImageRequestCount, resolveSource func(string) string) (int64, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return offset, 0, 0, err
	}
	defer f.Close()
	return parseReader(ctx, f, offset, counts, resolveSource)
}

func parseReader(ctx context.Context, f *os.File, offset int64, counts map[statKey]*store.ImageRequestCount, resolveSource func(string) string) (int64, int, int, error) {
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset, 0, 0, err
	}
	reader := bufio.NewReaderSize(f, 1<<20)
	var consumed = offset
	var lines, skipped int
	for {
		line, readErr := reader.ReadString('\n')
		if strings.HasSuffix(line, "\n") {
			consumed += int64(len(line))
			lines++
			item, ok := parseManifestRequest(strings.TrimSpace(line), resolveSource)
			if !ok {
				skipped++
			} else {
				key := statKey{Repository: item.Repository, Reference: item.Reference, Date: item.Date}
				existing := counts[key]
				if existing == nil {
					counts[key] = &item
				} else {
					existing.Count += item.Count
					if item.LastRequestedAt > existing.LastRequestedAt {
						existing.LastRequestedAt = item.LastRequestedAt
					}
				}
			}
			if lines%1000 == 0 {
				if err := ctx.Err(); err != nil {
					return consumed, lines, skipped, err
				}
			}
		}
		if readErr == io.EOF {
			return consumed, lines, skipped, nil
		}
		if readErr != nil {
			return consumed, lines, skipped, readErr
		}
	}
}

func parseManifestRequest(line string, resolveSource func(string) string) (store.ImageRequestCount, bool) {
	var entry accessEntry
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		return store.ImageRequestCount{}, false
	}
	// Docker resolves a tag with HEAD and then fetches platform manifests by
	// digest. Some clients use GET for the tag request, so both methods are
	// counted as tag requests.
	if (entry.Method != "GET" && entry.Method != "HEAD") || entry.Status < 200 || entry.Status >= 300 {
		return store.ImageRequestCount{}, false
	}
	match := manifestPathPattern.FindStringSubmatch(entry.URI)
	if match == nil {
		return store.ImageRequestCount{}, false
	}
	repository, err := url.PathUnescape(match[1])
	if err != nil || repository == "" {
		return store.ImageRequestCount{}, false
	}
	reference, err := url.PathUnescape(match[2])
	if err != nil || reference == "" {
		return store.ImageRequestCount{}, false
	}
	// Digest requests are part of one pull and are not a version/tag, so
	// counting them would multiply a single pull.
	if digestReferencePattern.MatchString(reference) {
		return store.ImageRequestCount{}, false
	}
	requestTime, err := time.Parse(time.RFC3339, entry.Time)
	if err != nil {
		return store.ImageRequestCount{}, false
	}
	requestTime = requestTime.UTC()
	sourceID := "docker"
	if resolveSource != nil {
		if resolved := resolveSource(entry.Host); resolved != "" {
			sourceID = resolved
		}
	}
	return store.ImageRequestCount{
		Repository:      sourceID + "~" + repository,
		Reference:       reference,
		Date:            requestTime.Format("2006-01-02"),
		Count:           1,
		LastRequestedAt: requestTime.Format(time.RFC3339),
	}, true
}

func fileInode(info os.FileInfo) int64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return int64(stat.Ino)
	}
	return 0
}
