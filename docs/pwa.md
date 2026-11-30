# Installable application (PWA)

> **Estado:** as-built
> **Última actualización:** 2026-11-29

## 1. Installed identity

The application is installable as a Progressive Web App. Its installed name is not the
installation's brand name:

| Language | Installed name |
| --- | --- |
| `es` | `Mesa de ayuda` |
| `en` | `Help desk` |

When `ENVIRONMENT` is not `prod`, ` (dev)` is appended to both the name and the short name. The
language is the installation language (`installation_settings.language`), not the browser language.

## 2. Manifest

The public endpoint `GET /api/settings/manifest.webmanifest` builds the manifest from the public
brand and the installation language. It returns `application/manifest+json` with `no-cache`:

- `name` and `short_name`;
- `lang`, `dir` and a translated description;
- `start_url`, `scope` and `id` at `/`;
- `display: standalone` and `orientation: any`;
- the institutional light color as `theme_color`;
- installable icons.

The manifest is served before authentication because the browser needs it for the install prompt.
Changing the language or the logo changes the manifest; an already installed shortcut may need to be
reinstalled to show the new name.

## 3. Icons

The install icon follows the same brand cascade as the site icon:

1. the custom site icon;
2. the custom light logo;
3. the custom dark logo;
4. the factory Catalina Support logo.

Custom raster logos are converted to square PNG icons of 192, 512 and 180 pixels by
`GET /api/settings/brand/site-icon?size=...`. The 512 maskable variant keeps extra padding. Factory
icons live in `frontend/public/pwa/`:

- `icon-192.png`;
- `icon-512.png`;
- `icon-maskable-512.png`;
- `apple-touch-icon.png`.

Custom SVG logos are valid for the interface and are declared as `sizes: any` in the manifest; Apple
devices use the factory PNG fallback because they require a raster touch icon.

## 4. Service workers

Production uses Angular's service worker (`ngsw-worker.js` plus `ngsw-config.json`). It caches the
application shell, JavaScript, CSS, fonts, icons and static assets. It does not cache `/api/**`,
authentication, tickets, attachments or any personal data.

Development uses `dev-sw.js`, a network-only service worker registered by `main.ts` when Angular runs
in development. It exists so the browser can consider the application installable; it deliberately
caches nothing.

## 5. Browser and platform support

| Platform | Browser | Install path |
| --- | --- | --- |
| Android | Chrome / Edge | Install prompt or menu |
| iOS / iPadOS | Safari | Add to Home Screen |
| Windows | Chrome / Edge | Install application |
| Linux | Chrome / Edge | Install application |
| macOS | Chrome / Edge | Install application |
| macOS | Safari 17+ | Add to Dock |

Firefox on desktop does not offer PWA installation. The application still opens normally there.

Installation requires a secure context. Production must use HTTPS. `localhost` is the secure-context
exception and is the supported development path through the SSH tunnel; plain HTTP on another host is
not installable.

## 6. Verification

- Unit tests cover the product names, environment suffix and brand metadata.
- The PWA E2E test reads the manifest, checks its installable fields and verifies the development
  service worker.
- `ng build --configuration production` must produce `ngsw-worker.js` and `ngsw.json`.
- Real installation prompts, icons and standalone windows are checked manually on each platform in
  the matrix above.
