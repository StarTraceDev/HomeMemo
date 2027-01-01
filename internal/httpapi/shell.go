// 仅缓存公共界面资源。Cache the public shell without credentials, API responses or originals.
package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
)

// workerScript 在注入登录令牌之前生成离线页。Build the fallback before injecting the login nonce.
func workerScript(index []byte) []byte {
	shell := bytes.Replace(index, []byte("</head>"), []byte(`<meta name="homememo-offline" content="1"></head>`), 1)
	paths := regexp.MustCompile(`/(?:assets/[a-zA-Z0-9_-]+\.(?:js|css)|homememo\.svg)`).FindAllString(string(shell), -1)
	data, _ := json.Marshal(shellString{string(shell), paths})
	return []byte(fmt.Sprintf("const version='hm-ui-%x', bundle=%s;\n", sha256.Sum256(shell), data) + worker)
}

type shellString struct {
	HTML  string   `json:"html"`
	Files []string `json:"files"`
}

const worker = `
self.addEventListener('install', event => event.waitUntil((async () => {
  const cache = await caches.open(version)
  await cache.addAll(bundle.files)
  await self.skipWaiting()
})()))
self.addEventListener('activate', event => event.waitUntil((async () => {
  for (const key of await caches.keys()) {
    if (key.startsWith('hm-ui-') && key !== version) await caches.delete(key)
  }
  await self.clients.claim()
})()))
self.addEventListener('fetch', event => {
  const request = event.request
  const url = new URL(request.url)
  if (request.method !== 'GET' || url.origin !== location.origin) return
  if (request.mode === 'navigate' && ['/', '/index.html'].includes(url.pathname)) {
    event.respondWith(fetch(request).catch(() => new Response(bundle.html, { headers: {
      'Content-Type': 'text/html; charset=utf-8',
      'Content-Security-Policy': "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob:; media-src blob:; connect-src 'self'; base-uri 'none'",
      'Cache-Control': 'no-store'
    }})))
  } else if (bundle.files.includes(url.pathname) && !url.search) {
    event.respondWith(caches.open(version).then(async cache => (await cache.match(request)) || fetch(request)))
  }
})
`
