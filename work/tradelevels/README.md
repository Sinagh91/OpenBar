# Trade Levels signal core

This package is the chart-independent core for the proposed Trade Levels drawing tool.

- A plan records symbol, BUY/SELL, MARKET/LIMIT/STOP, a single price or entry range, stop loss, ordered take-profit targets, and leverage.
- Validation rejects invalid geometry before a signal can be previewed or sent.
- `TargetLevels` creates numbered 1R, 2R, 3R... targets from the entry-to-stop distance.
- `RenderTelegram` produces the Persian Telegram caption using the supplied template and the agreed LBank/guide/alerts links.

## Integration still required

The desktop UI must create/update this Plan from chart anchors, show an editable preview, and obtain explicit confirmation. The chart renderer must export the matching chart image. The existing Signal Bot Telegram client can then send the image with the rendered caption. This package deliberately does not send messages or access credentials.

Run from `work/`:

```sh
go test ./tradelevels
```
