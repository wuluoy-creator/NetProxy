import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const [target, output] = process.argv.slice(2)
if (!['android', 'host-test'].includes(target) || !output) {
  throw new Error('build-core.mjs <android|host-test> <output>')
}
const root = fileURLToPath(new URL('../../', import.meta.url))
const { repo, currentVersion, buildTags } = JSON.parse(readFileSync(resolve(root, '.github/resources.json'))).singBox
const daemon = resolve(root, 'src/netproxyd')
const toolchain = execFileSync('go', ['-C', daemon, 'env', 'GOVERSION'], { encoding: 'utf8' }).trim()
const core = JSON.parse(execFileSync('go', ['-C', daemon, 'mod', 'download', '-json', 'github.com/sagernet/sing-box']))
if (core.Path !== 'github.com/' + repo || core.Version !== currentVersion) {
  throw new Error('sing-box 版本与 go.mod 不一致')
}

if (target === 'host-test' && process.platform !== 'linux') throw new Error('TargetCore 验证需要 Linux 主机')
const env = { ...process.env, GOTOOLCHAIN: toolchain, GOOS: target === 'android' ? 'android' : 'linux', CGO_ENABLED: '0' }
if (target === 'android') {
  env.GOARCH = 'arm64'
  env.CGO_ENABLED = '1'
  env.CC = execFileSync(process.execPath, [resolve(root, '.github/scripts/android-cc.mjs')], { encoding: 'utf8' }).trim()
}
mkdirSync(dirname(output), { recursive: true })
execFileSync('go', ['-C', core.Dir, 'build', '-mod=readonly', '-trimpath', '-buildvcs=false',
  '-tags', buildTags.join(','), '-ldflags', '-checklinkname=0 -s -w -X github.com/sagernet/sing-box/constant.Version=' + currentVersion.slice(1),
  '-o', resolve(output), './cmd/sing-box'], { env, stdio: ['ignore', 'inherit', 'inherit'] })
