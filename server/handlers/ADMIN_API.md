# Admin API

Все пути начинаются с `/api`, используют текущую session cookie и требуют активного admin. Списки остаются JSON-массивами без envelope.

| Метод | Путь | Ответ |
|---|---|---|
| GET | `/admin/users?q=&limit=500&offset=0` | `[{id,name,email,role,banned}]` |
| PATCH | `/admin/users/{id}` | `{id,name,email,role,banned}`; необязательные `name`, `email`, `role` |
| POST | `/admin/users/{id}/ban` | 204 |
| POST | `/admin/users/{id}/unban` | 204 |
| DELETE | `/admin/users/{id}` | 204 |
| GET | `/admin/audit?limit=500&offset=0` | `[{id,actorId,targetId,action,createdAt}]` |

ID — строки, createdAt — Unix seconds. Роли: user/moderator/admin. Сортировка по ID по убыванию. Limit: 1–500, offset: 0–100000; неверные значения возвращают 422. Offset-пагинация не гарантирует snapshot при параллельных вставках. Поиск пользователей выполняется в SQL до LIMIT: точный ID или буквальная подстрока имени/email; SQLite lower регистронезависим для ASCII, но не кириллицы.

Email conflict: 409 `email_exists`; ban/delete/demotion закреплённого env-admin: 409 `protected_admin`; последнего активного admin: 409 `invalid_state`. Домен photomap.invalid зарезервирован, новые адреса в нём отклоняются с 422. Старые коллизии не захватываются.

Audit actions: update/ban/unban/delete с targetId пользователя; photo.edit/photo.approve/photo.reject/photo.restore/photo.unpublish с targetId фотографии. Журнал не содержит значений профиля или содержимого карточек. Запись и действие атомарны.

Moderator/admin используют прежние `/moderation/photos` маршруты; список поддерживает query (ID или подстрока названия) и status. Проверки защищённых чтений и мутаций учитывают актуальное состояние аккаунта.

Удаление логическое: имя/email/hash заменяются, сессии, звёзды и записи возврата удаляются, фотографии передаются PhotoMap. Псевдонимный ID, дата создания, история жалоб/модерации и содержимое фотографий сохраняются. Это не полное стирание персональных данных; резервные копии автоматически не очищаются.
