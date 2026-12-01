// Optional asset-authoring tool: requires sharp (validated with 0.35.5).
// Run from any directory: node scripts/build-icons.cjs
// Generated PNG/ICO files are checked in; normal Wails builds do not need sharp.
const fs = require('node:fs/promises')
const path = require('node:path')
const sharp = require('sharp')

async function main() {
  const root = path.resolve(__dirname, '..')
  const source = await fs.readFile(path.join(root, 'build/appicon.svg'))
  await sharp(source, { density: 384 }).resize(1024, 1024).png().toFile(path.join(root, 'build/appicon.png'))
  const sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
  const images = await Promise.all(sizes.map(size => sharp(source, { density: 384 }).resize(size, size).png().toBuffer()))
  const header = Buffer.alloc(6 + sizes.length * 16)
  header.writeUInt16LE(1, 2)
  header.writeUInt16LE(sizes.length, 4)
  let offset = header.length
  images.forEach((image, i) => {
    const entry = 6 + i * 16
    header[entry] = header[entry + 1] = sizes[i] === 256 ? 0 : sizes[i]
    header.writeUInt16LE(1, entry + 4)
    header.writeUInt16LE(32, entry + 6)
    header.writeUInt32LE(image.length, entry + 8)
    header.writeUInt32LE(offset, entry + 12)
    offset += image.length
  })
  await fs.mkdir(path.join(root, 'build/windows'), { recursive: true })
  await fs.writeFile(path.join(root, 'build/windows/icon.ico'), Buffer.concat([header, ...images]))
  console.log('Generated build/appicon.png and build/windows/icon.ico from appicon.svg')
}
main().catch(error => { console.error(error); process.exitCode = 1 })
