package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const manifestAccept = "application/vnd.docker.distribution.manifest.v2+json, " +
	"application/vnd.oci.image.manifest.v1+json, " +
	"application/vnd.docker.distribution.manifest.list.v2+json, " +
	"application/vnd.oci.image.index.v1+json"

type RegistryClient struct {
	BaseURL  string
	HTTP     *http.Client
	BlobHTTP *http.Client
}

func NewRegistryClient(baseURL string) *RegistryClient {
	return &RegistryClient{
		BaseURL:  baseURL,
		HTTP:     &http.Client{Timeout: 30 * time.Second},
		BlobHTTP: &http.Client{},
	}
}

func (c *RegistryClient) ListRepositories(ctx context.Context) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v2/_catalog?n=1000", nil)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog: unexpected status %s", resp.Status)
	}
	var body struct {
		Repositories []string `json:"repositories"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body.Repositories, nil
}

func (c *RegistryClient) ListTags(ctx context.Context, name string) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/v2/"+name+"/tags/list", nil)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("repository %q not found", name)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("tags list: %s: %s", resp.Status, b)
	}
	var body struct {
		Tags []string `json:"tags"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body.Tags, nil
}

func (c *RegistryClient) DeleteManifest(ctx context.Context, name, reference string) (string, error) {
	digest, err := c.manifestDigest(ctx, name, reference)
	if err != nil {
		return "", err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodDelete, c.BaseURL+"/v2/"+name+"/manifests/"+digest, nil)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("delete manifest: %s: %s", resp.Status, b)
	}
	return digest, nil
}

func (c *RegistryClient) CopyTag(ctx context.Context, name, source, target string) error {
	body, mediaType, err := c.getManifest(ctx, name, source)
	if err != nil {
		return err
	}
	if mediaType == "" {
		mediaType = "application/vnd.docker.distribution.manifest.v2+json"
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut,
		c.BaseURL+"/v2/"+name+"/manifests/"+target, bytes.NewReader(body))
	req.Header.Set("Content-Type", mediaType)
	req.Header.Set("Accept", manifestAccept)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("copy tag: %s: %s", resp.Status, b)
	}
	return nil
}

type manifestDescriptor struct {
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

// CacheImage asks the local registry to fetch a manifest and all referenced
// blobs. It is used by the admin console after an administrator manually
// requests an image to be cached.
func (c *RegistryClient) CacheImage(ctx context.Context, name, reference string, progress func(done, total int64, message string)) error {
	if progress == nil {
		progress = func(int64, int64, string) {}
	}
	var done, total int64
	visitedManifests := make(map[string]bool)
	visitedBlobs := make(map[string]bool)

	var walk func(reference string, depth int) error
	walk = func(reference string, depth int) error {
		if depth > 4 {
			return errors.New("manifest nesting is too deep")
		}
		if visitedManifests[reference] {
			return nil
		}
		visitedManifests[reference] = true
		body, mediaType, err := c.getManifest(ctx, name, reference)
		if err != nil {
			return err
		}
		if strings.Contains(mediaType, "manifest.list") || strings.Contains(mediaType, "image.index") {
			var index struct {
				Manifests []manifestDescriptor `json:"manifests"`
			}
			if err := json.Unmarshal(body, &index); err != nil {
				return err
			}
			for _, child := range index.Manifests {
				if child.Digest == "" {
					continue
				}
				if err := walk(child.Digest, depth+1); err != nil {
					return err
				}
			}
			return nil
		}
		var manifest struct {
			Config manifestDescriptor   `json:"config"`
			Layers []manifestDescriptor `json:"layers"`
		}
		if err := json.Unmarshal(body, &manifest); err != nil {
			return err
		}
		blobs := append([]manifestDescriptor{manifest.Config}, manifest.Layers...)
		for _, blob := range blobs {
			if blob.Size > 0 {
				total += blob.Size
			}
		}
		progress(done, total, "fetching layers")
		for _, blob := range blobs {
			if blob.Digest == "" || visitedBlobs[blob.Digest] {
				continue
			}
			visitedBlobs[blob.Digest] = true
			if err := c.cacheBlob(ctx, name, blob.Digest, func(size int64) {
				done += size
				progress(done, total, "fetching layers")
			}); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(reference, 0)
}

func (c *RegistryClient) getManifest(ctx context.Context, name, reference string) ([]byte, string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		c.BaseURL+"/v2/"+name+"/manifests/"+reference, nil)
	req.Header.Set("Accept", manifestAccept)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, "", fmt.Errorf("manifest %s:%s: %s: %s", name, reference, resp.Status, b)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	mediaType := resp.Header.Get("Content-Type")
	if index := strings.IndexByte(mediaType, ';'); index >= 0 {
		mediaType = mediaType[:index]
	}
	return body, strings.TrimSpace(mediaType), nil
}

func (c *RegistryClient) cacheBlob(ctx context.Context, name, digest string, progress func(int64)) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet,
		c.BaseURL+"/v2/"+name+"/blobs/"+digest, nil)
	client := c.BlobHTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("blob %s: %s: %s", digest, resp.Status, b)
	}
	buffer := make([]byte, 128*1024)
	for {
		n, err := resp.Body.Read(buffer)
		if n > 0 {
			progress(int64(n))
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (c *RegistryClient) manifestDigest(ctx context.Context, name, reference string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, c.BaseURL+"/v2/"+name+"/manifests/"+reference, nil)
	req.Header.Set("Accept", manifestAccept)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("manifest %s:%s: status %s", name, reference, resp.Status)
	}
	d := resp.Header.Get("Docker-Content-Digest")
	if d == "" {
		return "", errors.New("missing Docker-Content-Digest header")
	}
	return d, nil
}
