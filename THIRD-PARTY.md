# Сторонние компоненты

TomorrowClient распространяется под AGPL-3.0-or-later (см. `LICENSE`).
Ниже — компоненты, попадающие в собираемый бинарник или в установщик, и их
лицензии.

## Компоненты текущей сборки

| Компонент | Лицензия |
|---|---|
| [Xray-core](https://github.com/XTLS/Xray-core) | MPL-2.0 (ядро, линкуется статически) |
| [Wails](https://github.com/wailsapp/wails) | MIT |
| [wireguard-windows/winipcfg](https://git.zx2c4.com/wireguard-windows/) | MIT |
| [Wintun](https://www.wintun.net/) | GPL-2.0 (поставляется как отдельная DLL, не линкуется) |
| [React](https://react.dev/), [Vite](https://vite.dev/), [Tailwind CSS](https://tailwindcss.com/) | MIT |
| [lucide-react](https://lucide.dev/) | ISC |
| [Sonner](https://sonner.emilkowal.ski/) | MIT |
| [country-flag-icons](https://github.com/catamphetamine/country-flag-icons) | MIT |

Шрифты в `frontend/src/fonts/`:

| Шрифт | Лицензия |
|---|---|
| Inter, Geist, Onest, JetBrains Mono | SIL Open Font License 1.1 |

Wintun поставляется установщиком как отдельная динамическая библиотека и
загружается в рантайме, а не линкуется в бинарник, поэтому его GPL-2.0 на
лицензию самой программы не влияет.

Полный список транзитивных зависимостей Go — в `go.sum`; для фронтенда —
в `frontend/bun.lock`.
