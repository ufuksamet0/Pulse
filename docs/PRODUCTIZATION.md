# Ürün durumu

CSV veri girişi, integer tick/lot eşleştirme, defter/risk, backtest, checkpoint ve izinli WebSocket.

## Mimari

Go API + atomik state, deterministik eşleştirme motoru, Next.js. Canlı para/broker bağlantısı kapsamda değildir.

## Kabul senaryosu

Simulation setup → Terminal karşıt emirleri → Portfolio/Ledger → aynı seed ile backtest karşılaştırması.

## Açık doğrulamalar

Tam terminal/checkpoint/reconnect tarayıcı senaryosu ve platform matrisi doğrulaması sürüyor.

CI tanımı `.github/workflows/verify.yml` içindedir; tanım eklenmesi başarılı CI çalışması anlamına gelmez.
