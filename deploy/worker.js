// Runs on Cloudflare, in front of Cloud Run, which has no custom domains in São Paulo.
// The secret lets the service refuse whoever goes around this Worker.
export default {
  async fetch(request, env) {
    // Only the host changes. Building the address from the path would let "//evil.example" pick
    // where the secret goes.
    const url = new URL(request.url)
    if (url.protocol === 'http:') {
      url.protocol = 'https:'
      return Response.redirect(url.href, 308)
    }
    url.host = env.ORIGIN_HOST
    if (url.pathname === '/ready' || url.pathname === '/health') {
      return new Response(null, { status: 404 }) // would keep the database awake
    }
    const headers = new Headers(request.headers)
    headers.set('X-Proxy-Secret', env.PROXY_SECRET)
    headers.set('X-Client-IP', request.headers.get('CF-Connecting-IP') ?? '')
    return fetch(new Request(url, { method: request.method, headers, body: request.body, redirect: 'manual', duplex: 'half' }))
  },
}
