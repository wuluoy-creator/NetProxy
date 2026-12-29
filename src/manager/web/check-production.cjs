// 用正式产物验证资源引用、首屏预算和控件，禁止连接真实管理 API。
const assert = require('node:assert/strict')
const { createHash } = require('node:crypto')
const { readFileSync, readdirSync, appendFileSync } = require('node:fs')
const { join, extname, relative } = require('node:path')
const { gzipSync, brotliCompressSync, constants } = require('node:zlib')
const { chromium } = require('playwright-core')

const root = process.argv[2]
const origin = 'http://127.0.0.1:19090'
const files = readdirSync(root, { recursive: true, withFileTypes: true })
const assets = new Map(files.filter(file => file.isFile()).map(file => {
  const name = join(file.parentPath, file.name)
  return ['/' + relative(root, name).replaceAll('\\', '/'), readFileSync(name)]
}))
const html = assets.get('/index.html').toString()
const scripts = [...assets.keys()].filter(path => path.endsWith('.js'))
assert.equal(scripts.length, 1)
const hash = createHash('sha256').update(assets.get(scripts[0])).digest('hex').slice(0, 20)
assert.ok(html.includes('src="./netproxy.' + hash + '.js"'), '入口脚本指纹错误')
const wasm = [...assets.keys()].filter(path => path.endsWith('.wasm'))
assert.equal(wasm.length, 2, '检查应用与 Skiko 的 Wasm 拆分')
for (const path of wasm) assert.match(path, /^\/[a-f0-9]{20}\.wasm$/, 'Wasm 缓存路径必须带内容指纹')
const startup = [...wasm, ...[...assets.keys()].filter(path => path.endsWith('/netproxy_ui.ttf'))]
assert.equal(startup.length, 3)
const types = { '.wasm': 'application/wasm', '.js': 'text/javascript', '.html': 'text/html' }

async function check() {
  const browser = await chromium.launch(process.env.CHROME_BIN
    ? { executablePath: process.env.CHROME_BIN } : { channel: 'chrome' })
  const failedBundle = Promise.withResolvers()
  try {
    let failBundle = true
    const page = await browser.newPage({ viewport: { width: 360, height: 800 }, locale: 'zh-CN' })
    page.setDefaultTimeout(15000)
    const errors = []
    const external = new Set()
    page.on('pageerror', error => errors.push(error.message))
    await page.route('**/*', async route => {
      const url = new URL(route.request().url())
      if (url.origin !== origin) {
        external.add(url.origin)
        return route.abort()
      }
      const path = url.pathname === '/' ? '/index.html' : url.pathname
      if (!assets.has(path)) return route.abort()
      if (failBundle && path === scripts[0]) {
        await failedBundle.promise
        return route.abort()
      }
      return route.fulfill({ body: assets.get(path), contentType: types[extname(path)] || 'application/octet-stream' })
    })
    await page.addInitScript(() => {
      const fetch = window.fetch.bind(window)
      window.panelRequests = []
      window.fetch = (url, options) => {
        if (!String(url).includes('/api/v1/')) return fetch(url, options)
        const request = new URL(url)
        window.apiOrigin = request.origin
        const path = request.pathname
        const topics = request.searchParams.get('topics')?.split(',') || []
        window.panelRequests.push({ path, topics })
        const reply = (code, data) => ({ schema: 1, ok: true, code, message: 'OK', data })
        const status = { state: 'ready', outbound_mode: 'Rule', available_outbound_modes: ['Rule', 'Direct'],
          core_started_at_millis: 1000, uptime_seconds: 129 }
        const traffic = { available: true, started_at_millis: 1000, status: {
          sampled_at_millis: 2000, uplink: 24576, downlink: 160000, cpu_percent: 24.5, memory_percent: 12.6,
          connections_in: 1, connections_out: 2, uplink_total: 1048576, downlink_total: 8388608,
        } }
        const policy = { groups: [], live: false, core_started_at_millis: 0, config_revision: 'fixture' }
        if (path.endsWith('/policy-groups')) return Promise.resolve(Response.json(reply('policy.groups', policy)))
        if (path.endsWith('/events')) {
          // 宿主只发送已订阅的主题；客户端收到未订阅的帧会结束读取。
          const frame = Object.entries({ status, traffic, groups: policy })
            .filter(([event]) => topics.includes(event))
            .map(([event, data]) => 'event: ' + event + '\ndata: ' + JSON.stringify(reply('fixture', data)) + '\n\n')
            .join('')
          return Promise.resolve(new Response(new ReadableStream({
            start(controller) { controller.enqueue(new TextEncoder().encode(frame)) }
          }), { headers: { 'Content-Type': 'text/event-stream' } }))
        }
        const info = { platform: 'android', capabilities: { inbound_backends: ['tun'], app_proxy: true } }
        return Promise.resolve(Response.json(path.endsWith('/info') ? reply('api.info', info) : reply('service.status', status)))
      }
    })
    await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' })
    await page.goto(origin + '/', { waitUntil: 'commit' })
    const progress = page.getByRole('progressbar', { name: 'NetProxy' })
    await progress.waitFor()
    assert.equal(await page.locator('html').getAttribute('lang'), 'zh')
    assert.equal(await progress.evaluate(node => getComputedStyle(node, '::after').animationName), 'none')
    failBundle = false
    failedBundle.resolve()
    await page.getByText('无法加载管理面板。', { exact: true }).waitFor()
    await page.getByRole('link', { name: '重试' }).click()
    await page.locator('#netproxy-startup').waitFor({ state: 'detached' })
    await page.getByRole('switch', { name: '服务状态' }).waitFor()
    assert.equal(await page.evaluate(() => window.apiOrigin), origin, '本机面板应沿用实际 API 端口')
    await page.getByRole('menu').filter({ hasText: /出站模式\s+Rule/ }).first().waitFor()
    // Compose 将服务状态、标题和速率合并到同一个无障碍节点。
    await page.getByText(/(?:^|\s)156 KB\/s(?:\s|$)/).waitFor()
    const ready = Math.round(await page.evaluate(() => performance.now()))
    const requests = await page.evaluate(() => performance.getEntriesByType('resource')
      .filter(r => r.name.startsWith(location.origin)).map(r => [new URL(r.name).pathname, r.initiatorType]))
    for (const path of startup) {
      assert.deepEqual(requests.filter(([url]) => path === url).map(([, type]) => type), ['link'], path)
    }
    assert.deepEqual([...external], [], '首屏不应请求外部字体或服务')
    await page.getByRole('tab', { name: '设置' }).click({ force: true })
    await page.getByRole('tab', { name: '设置', selected: true }).waitFor()
    await page.getByRole('button', { name: /入站设置/ }).first().waitFor()
    assert.equal(await page.evaluate(() => window.panelRequests.some(({ path, topics }) =>
      path.endsWith('/policy-groups') || topics.includes('groups'))), false, '预组合代理页不应读取策略组')
    await page.getByRole('tab', { name: '代理' }).click({ force: true })
    await page.getByText('尚未配置策略组', { exact: true }).waitFor()
    assert.equal(await page.evaluate(() => window.panelRequests.some(({ topics }) => topics.includes('groups'))), true)
    assert.deepEqual(errors, [])
    const bodies = [Buffer.from(html), ...requests.map(([path]) => assets.get(path)).filter(Boolean)]
    const bytes = fn => bodies.reduce((sum, data) => sum + fn(data).length, 0)
    const raw = bytes(data => data)
    const gzip = bytes(gzipSync)
    const br = bytes(data => brotliCompressSync(data, { params: { [constants.BROTLI_PARAM_QUALITY]: 6 } }))
    const summary = 'Web 首屏（本地模拟 API）：' + ready + ' ms，原始 / gzip / Brotli 6：' +
      [raw, gzip, br].map(n => (n / 1048576).toFixed(2)).join(' / ') + ' MiB'
    console.log(summary)
    if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, summary + '\n')
    assert.ok(raw <= 17 * 1048576 && gzip <= 5.75 * 1048576 && br <= 5 * 1048576, '首屏资源超出预算')
  } finally {
    failedBundle.resolve()
    await browser.close()
  }
}

check().catch(error => { console.error(error); process.exitCode = 1 })
