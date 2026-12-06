# PhotoMap

Фотокарта на Vue, TypeScript, Tailwind CSS и MapLibre. OpenFreeMap отдаёт базовую карту. Go API отвечает за снимки, серии, сессии, загрузки и модерацию.

## Локальный запуск

Нужны Node.js 26.13.1 LTS и npm 12.2.3. Для проверки Vue используется TypeScript 6.0.3: ветка 7.x пока не поддерживает API компилятора, необходимый `vue-tsc`.

Worker MapLibre настраивается в [src/main.ts](src/main.ts) через Vite `?worker&url`, чтобы сборка включала отдельный файл для обработки карты.

1. Заполни корневой `.env` по [шаблону настроек](../.env.example). Серверу нужны инициализированная `photomap.db`, каталог `media`, `JWT_SECRET` и параметры администратора `ADMIN_NAME`, `ADMIN_EMAIL`, `ADMIN_PASSWORD`. В каталоге `server` загрузи настройки и запусти Go:

   ```sh
   set -a
   . ../.env
   set +a
   go run ./cmd
   ```

   Сервер слушает порт `8080`. Сохраняй одно значение `JWT_SECRET` между запусками, если хочешь сохранить действующие сессии.

2. В каталоге `web` выполни:

   ```sh
   npm ci
   npm run dev
   ```

   Открой адрес, который покажет Vite. Он перенаправляет `/api` на `http://localhost:8080`, сохраняя заголовок `Host`. Если сервер слушает по другому адресу, задай `PHOTOMAP_API_TARGET` перед запуском Vite.

Для проверки собранного фронтенда локально используй `npm run build` и затем `npm run preview`. Preview тоже проксирует `/api`.

## Публичный запуск

Для текущего развёртывания по HTTP используй [Docker Compose из корня проекта](../README.md#запуск-в-docker) с `COOKIE_SECURE=false`. Nginx отдаёт сборку и направляет `/api/` в Go с того же адреса. При отдельном размещении статики выполни `npm ci` и `npm run build`, затем настрой такой же прокси. Сервер создаёт закреплённую учётную запись администратора с правами модератора из окружения перед запуском HTTP. Каталог `media` доступен только процессу Go и через его маршруты.

Пример для блока Nginx. Укажи фактический каталог сборки и адрес Go. После подключения HTTPS задай `COOKIE_SECURE=true`:

```nginx
root /var/www/photomap;

location / {
    try_files $uri $uri/ /index.html;
}

location /api/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $http_host;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_buffering off;
    proxy_read_timeout 60s;
    client_max_body_size 11m;
}
```

Так браузер использует одну сессию и для API, и для закрытых изображений. Отключение буферизации позволяет доставлять события карты сразу. Для базовой карты нужен доступ к OpenFreeMap.

[Контракт Go API](API.md)
