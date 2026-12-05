interface SEOOptions {
  title: string
  description: string
  robots?: string
  image?: string
  canonical?: string
}

function setMeta(selector: string, attribute: string, value: string) {
  let element = document.head.querySelector<HTMLMetaElement>(selector)
  if (!element) {
    element = document.createElement('meta')
    const [key, name] = selector.replace(/^meta\[|\]$/g, '').split('=')
    element.setAttribute(key, name.replaceAll('"', ''))
    document.head.appendChild(element)
  }
  element.setAttribute(attribute, value)
}

export function setSEO({ title, description, robots = 'index,follow', image, canonical: canonicalURL }: SEOOptions) {
  document.title = title
  setMeta('meta[name="description"]', 'content', description)
  setMeta('meta[name="robots"]', 'content', robots)
  setMeta('meta[property="og:title"]', 'content', title)
  setMeta('meta[property="og:description"]', 'content', description)
  const canonical = document.head.querySelector<HTMLLinkElement>('link[rel="canonical"]')
  if (robots.startsWith('noindex')) {
    canonical?.remove()
  } else {
    const link = canonical ?? document.createElement('link')
    link.rel = 'canonical'
    link.href = canonicalURL ?? window.location.href
    if (!canonical) document.head.appendChild(link)
  }
  if (image) setMeta('meta[property="og:image"]', 'content', new URL(image, window.location.origin).toString())
  else document.head.querySelector('meta[property="og:image"]')?.remove()
}
