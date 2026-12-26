"""Build a separate BLE-free Studio project. Never package this directory."""
import argparse
import json
from pathlib import Path
from shutil import copyfile

root = Path(__file__).resolve().parent
src = root / 'app'
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('--test', action='store_true', help='Build outside the Studio watch directory')
args = parser.parse_args()
out = root.parent / 'build' / ('xtapp-test' if args.test else 'xtapp-preview')
(out / 'domain').mkdir(parents=True, exist_ok=True)
(out / 'ui').mkdir(parents=True, exist_ok=True)
(out / 'assets').mkdir(parents=True, exist_ok=True)
(out / 'widgets').mkdir(parents=True, exist_ok=True)
manifest = json.loads((src / 'manifest.json').read_text(encoding='utf-8'))
manifest['app_id'] += '.preview'
manifest['display_name'] = 'InkPerch 预览'
if 'ble' in manifest.get('requires', []):
  manifest['requires'].remove('ble')
manifest.setdefault('requires', []).append('left')
if 'ble' in manifest.get('permissions', []):
  manifest['permissions'].remove('ble')
(out / 'manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
copyfile(src / 'domain/receiver.lua', out / 'domain/receiver.lua')
if (src / 'ui/board.lua').is_file():
  copyfile(src / 'ui/board.lua', out / 'ui/board.lua')
if (src / 'lockscreen.lua').is_file():
  copyfile(src / 'lockscreen.lua', out / 'lockscreen.lua')
widgets_src = src / 'widgets'
if widgets_src.is_dir():
  for item in widgets_src.iterdir():
    if item.is_file() and item.suffix.lower() == '.json':
      copyfile(item, out / 'widgets' / item.name)
assets_src = src / 'assets'
if assets_src.is_dir():
  for item in assets_src.iterdir():
    if item.is_file() and item.suffix.lower() in {'.png', '.xic'}:
      copyfile(item, out / 'assets' / item.name)
copyfile(root / 'preview.lua', out / 'preview_mock.lua')
entry = (src / 'index.lua').read_text(encoding='utf-8')
(out / 'index.lua').write_text(
  entry + "\nrequire('preview_mock')(start, function() return note end)\n",
  encoding='utf-8',
)
print(out)
