<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight, Check, Menu, Monitor, Moon, Sun, X,
} from 'lucide-vue-next'
import LanguagePicker from './components/LanguagePicker.vue'
import ExplorePage from './components/ExplorePage.vue'
import StatusPage from './components/StatusPage.vue'
import AnnouncementsPage from './components/AnnouncementsPage.vue'
import HelpPage from './components/HelpPage.vue'
import AdminPage from './components/AdminPage.vue'
import { readPreference, savePreference, type Locale } from './locales'

const { t, locale } = useI18n()
const pathname = window.location.pathname.replace(/\/+$/, '') || '/'
const isStatusPage = pathname === '/status'
const isAnnouncementsPage = pathname === '/announcements'
const isHelpPage = pathname === '/help'
const isAdminPage = pathname === '/admin' || pathname.startsWith('/admin/')
const isExplorePage = !isStatusPage && !isAnnouncementsPage && !isHelpPage && !isAdminPage

type Theme = 'light' | 'dark' | 'system'
const storedTheme = readPreference('mirrorits.theme')
const theme = ref<Theme>(storedTheme === 'light' || storedTheme === 'dark' ? storedTheme : 'system')
const systemDark = window.matchMedia('(prefers-color-scheme: dark)')
const prefersDark = ref(systemDark.matches)
const dark = computed(() => theme.value === 'dark' || (theme.value === 'system' && prefersDark.value))
const brandLogo = computed(() => dark.value ? '/assets/mirrorOUC.png' : '/assets/mirrorOUC_dark.png')
const themeOpen = ref(false)
const mobileOpen = ref(false)
const themeRoot = ref<HTMLElement>()
const explorePage = ref<InstanceType<typeof ExplorePage>>()
const themes: Theme[] = ['light', 'dark', 'system']
const themeIcons = { light: Sun, dark: Moon, system: Monitor }

const navigation = [
  { key: 'explore', href: '/', active: isExplorePage, external: false, cta: false },
  { key: 'status', href: '/status', active: isStatusPage, external: false, cta: false },
  { key: 'announcements', href: '/announcements', active: isAnnouncementsPage, external: false, cta: false },
  { key: 'help', href: '/help/', active: isHelpPage, external: false, cta: false },
  { key: 'clubNews', href: 'https://www.itouc.cn/news/', active: false, external: true, cta: false },
  { key: 'feedback', href: 'https://git.itouc.cn/ITStudio_OUC/MirrorITS-Docker/issues', active: false, external: true, cta: false },
  { key: 'mainSite', href: 'https://mirrors.app.itstudio.club/', active: false, external: true, cta: true },
]

function pageTitle() {
  const section = isAdminPage ? t('admin.title') : isStatusPage ? t('status.title') : isAnnouncementsPage ? t('announcements.title') : isHelpPage ? t('help.title') : t('images.title')
  return `${section} · ${t('common.brand')} ${t('common.product')}`
}

watch(dark, (value) => {
  document.documentElement.dataset.theme = value ? 'dark' : 'light'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', value ? '#0d1117' : '#ffffff')
}, { immediate: true })
watch(theme, (value) => savePreference('mirrorits.theme', value))
watch(locale, (value) => {
  document.documentElement.lang = value
  document.title = pageTitle()
  savePreference('mirrorits.locale', value)
}, { immediate: true })

function selectTheme(value: Theme) {
  theme.value = value
  themeOpen.value = false
}
function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    themeOpen.value = false
    mobileOpen.value = false
  }
  const target = event.target as HTMLElement
  if (isExplorePage && !['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName) && !target.isContentEditable
    && ((event.key === 'k' && (event.ctrlKey || event.metaKey)) || event.key === '/')) {
    event.preventDefault()
    explorePage.value?.focusSearch()
  }
}
function outsideClick(event: MouseEvent) {
  if (!themeRoot.value?.contains(event.target as Node)) themeOpen.value = false
}
function onSystemTheme(event: MediaQueryListEvent) {
  prefersDark.value = event.matches
}
onMounted(() => {
  document.addEventListener('keydown', onKeydown)
  document.addEventListener('click', outsideClick)
  systemDark.addEventListener('change', onSystemTheme)
})
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  document.removeEventListener('click', outsideClick)
  systemDark.removeEventListener('change', onSystemTheme)
})
</script>

<template>
  <a class="skip-link" :href="isAdminPage ? '#administration' : isStatusPage ? '#site-status' : isAnnouncementsPage ? '#announcements' : isHelpPage ? '#help' : '#mirrors'">{{ t(isAdminPage ? 'common.skipAdmin' : isStatusPage ? 'common.skipStatus' : isAnnouncementsPage ? 'common.skipAnnouncements' : isHelpPage ? 'common.skipHelp' : 'common.skip') }}</a>

  <header class="site-header">
    <a href="/" class="brand" :aria-label="t('common.siteName')">
      <span class="brand-logo"><img :src="brandLogo" alt="" width="2000" height="579" /></span>
    </a>
    <nav class="desktop-nav" :aria-label="t('common.menu')">
      <a
        v-for="item in navigation"
        :key="item.key"
        class="nav-link"
        :class="{ active: item.active, 'nav-cta': item.cta }"
        :href="item.href"
        :target="item.external ? '_blank' : undefined"
        :rel="item.external ? 'noopener noreferrer' : undefined"
        :aria-current="item.active ? 'page' : undefined"
      >
        {{ t(`common.nav.${item.key}`) }}
        <ArrowUpRight v-if="item.cta" :size="14" aria-hidden="true" />
      </a>
    </nav>
    <div class="header-tools">
      <LanguagePicker @open="themeOpen = false" />
      <span class="tool-divider" />
      <div ref="themeRoot" class="theme-picker">
        <button class="icon-button" :aria-label="t('common.theme')" :aria-expanded="themeOpen" aria-controls="theme-options" @click="themeOpen = !themeOpen">
          <component :is="themeIcons[theme]" :size="19" />
        </button>
        <div v-if="themeOpen" id="theme-options" class="theme-options" role="group" :aria-label="t('common.theme')">
          <button v-for="choice in themes" :key="choice" :aria-pressed="theme === choice" @click="selectTheme(choice)">
            <component :is="themeIcons[choice]" :size="16" />{{ t(`common.themes.${choice}`) }}<Check v-if="theme === choice" class="theme-check" :size="15" />
          </button>
        </div>
      </div>
      <button class="icon-button mobile-toggle" :aria-label="t('common.menu')" :aria-expanded="mobileOpen" aria-controls="mobile-nav" @click="mobileOpen = !mobileOpen">
        <X v-if="mobileOpen" :size="21" /><Menu v-else :size="21" />
      </button>
    </div>
    <nav v-if="mobileOpen" id="mobile-nav" class="mobile-nav" :aria-label="t('common.menu')">
      <a
        v-for="item in navigation"
        :key="item.key"
        :href="item.href"
        :target="item.external ? '_blank' : undefined"
        :rel="item.external ? 'noopener noreferrer' : undefined"
        :aria-current="item.active ? 'page' : undefined"
        :class="{ 'nav-mobile-cta': item.cta }"
        @click="!item.external && (mobileOpen = false)"
      >
        {{ t(`common.nav.${item.key}`) }}
        <ArrowUpRight v-if="item.external" :size="14" aria-hidden="true" />
      </a>
    </nav>
  </header>

  <main class="page-width">
    <AdminPage v-if="isAdminPage" />
    <StatusPage v-else-if="isStatusPage" />
    <AnnouncementsPage v-else-if="isAnnouncementsPage" />
    <HelpPage v-else-if="isHelpPage" />
    <ExplorePage v-else ref="explorePage" />
  </main>

  <div v-if="!isAdminPage" class="footer-affiliations">
    <a class="footer-affiliation footer-studio" href="https://www.itouc.cn/" target="_blank" rel="noopener noreferrer" :aria-label="t('common.studio')">
      <img src="/assets/itstudio.png" alt="" width="3849" height="990" />
    </a>
    <a class="footer-affiliation footer-university" href="https://www.ouc.edu.cn/" target="_blank" rel="noopener noreferrer" :aria-label="t('common.university')">
      <img src="/assets/ouc.png" alt="" width="4384" height="1106" />
    </a>
  </div>

  <footer v-if="!isAdminPage" class="site-footer">
    <div class="page-width">
      <div class="footer-main">
        <div class="footer-identity">
          <a href="/" class="footer-brand" :aria-label="t('common.siteName')">
            <img :src="brandLogo" alt="" width="2000" height="579" />
          </a>
          <p>{{ t('common.footer') }}</p>
        </div>
        <nav class="footer-links" :aria-label="t('common.footerLinks')">
          <h2>{{ t('common.footerLinks') }}</h2>
          <ul>
            <li><a href="https://www.ouc.edu.cn/" target="_blank" rel="noopener noreferrer">{{ t('common.university') }}</a></li>
            <li><a href="https://www.itouc.cn/" target="_blank" rel="noopener noreferrer">{{ t('common.studio') }}</a></li>
            <li><a href="https://it.ouc.edu.cn/" target="_blank" rel="noopener noreferrer">{{ t('common.faculty') }}</a></li>
            <li><a href="https://honor.itouc.cn/" target="_blank" rel="noopener noreferrer">{{ t('common.studioHonors') }}</a></li>
            <li><a href="https://git.itouc.cn/" target="_blank" rel="noopener noreferrer">{{ t('common.gitPlatform') }}</a></li>
            <li><a href="https://blog.itouc.cn/" target="_blank" rel="noopener noreferrer">{{ t('common.studioBlog') }}</a></li>
          </ul>
        </nav>
        <section class="footer-contact">
          <h2>{{ t('common.footerContact') }}</h2>
          <a href="mailto:contact@itstudio.club">{{ t('common.contactEmail') }}</a>
          <address>{{ t('common.studioAddress') }}</address>
        </section>
      </div>
    </div>
  </footer>
</template>
