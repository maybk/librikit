export const GITHUB_REPO_SLUG = 'maybk/librikit'
export const GITHUB_REPO_LABEL = `github.com/${GITHUB_REPO_SLUG}`
export const GITHUB_REPO_URL = `https://${GITHUB_REPO_LABEL}`
export const GITHUB_RELEASES_URL = `${GITHUB_REPO_URL}/releases`

const RELEASE_URL_RE = new RegExp(
  `^https://github\\.com/${GITHUB_REPO_SLUG}/releases(?:/tag/([^/?#\\\\]+))?$`,
  'i',
)

export function isValidReleaseUrl(url: string | undefined | null): url is string {
  return Boolean(url && RELEASE_URL_RE.test(url.trim()))
}

export function extractReleaseTag(url: string | undefined | null): string | undefined {
  if (!url) return undefined
  const match = url.trim().match(RELEASE_URL_RE)
  if (!match) return undefined
  return match[1] ? decodeURIComponent(match[1]) : ''
}
