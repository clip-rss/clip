"""Build labeled legacy/native comparison sheets; these are component evidence.

Requires Pillow. Run from the repository root, passing a fresh destination.
"""

import argparse
import json
from pathlib import Path

from PIL import Image, ImageDraw, ImageOps


SCREENS = {
    'shell': 'component-comparison',
    'subscription': 'subscription-comparison',
    'subscription-detected': 'subscription-states/detected',
    'subscription-duplicate': 'subscription-states/duplicate',
    'subscription-error': 'subscription-states/error',
    'edit': 'edit-comparison',
    'info': 'info-comparison',
    'delete': 'delete-comparison',
    'inline-new': 'inline-comparison',
    'category-selected': 'category-comparison-v2',
    'category-warning': 'retention-comparison/warning',
    'category-full': 'retention-comparison/full',
    'history': 'history-comparison',
    'search': 'search-comparison',
    'loading': 'loading-comparison',
    'empty': 'empty-comparison/empty',
    'empty-unread': 'empty-comparison/empty-unread',
    'empty-search': 'empty-comparison/empty-search',
    'summary': 'summary-comparison',
    'filter-menu': 'menu-comparison/filter',
    'batch-menu': 'menu-comparison/batch',
    'sort-menu': 'menu-comparison/sort',
    'add-menu': 'menu-comparison/add',
    'feed-menu': 'menu-comparison/feed',
    'feed-menu-danger': 'menu-comparison/feed-danger',
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--native', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=False)
    evidence = []
    for screen, legacy in SCREENS.items():
        sheet = Image.new('RGB', (1800, 500), '#dddddd')
        draw = ImageDraw.Draw(sheet)
        for row, theme in enumerate(('light', 'dark')):
            for col, size in enumerate(('800x600', '1200x800', '1600x900')):
                prefix = 'native' if screen == 'shell' else f'native-{screen}'
                pair = (
                    Path('screenshot/phase04a') / legacy / f'legacy-{theme}-{size}.png',
                    args.native / f'{prefix}-{theme}-{size}.png',
                )
                for side, path in enumerate(pair):
                    left, top = col * 600 + side * 300, row * 250
                    label = f'{"legacy" if side == 0 else "native"} {theme} {size}'
                    draw.text((left + 4, top + 4), label, fill='black')
                    if path.exists():
                        with Image.open(path) as source:
                            thumb = ImageOps.contain(source.convert('RGB'), (300, 225))
                        sheet.paste(thumb, (left, top + 22))
                    else:
                        draw.text((left + 4, top + 40), 'MISSING - not accepted', fill='red')
                    evidence.append({'screen': screen, 'source': str(path), 'exists': path.exists()})
        sheet.save(args.output / f'{screen}.png')
    (args.output / 'sources.json').write_text(json.dumps(evidence, indent=2), encoding='utf-8')
    missing = [item for item in evidence if not item['exists']]
    print(f'{len(SCREENS)} sheets, {len(evidence)} sources, {len(missing)} missing')
    if missing:
        raise SystemExit(1)


if __name__ == '__main__':
    main()
