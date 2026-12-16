# Документация по API MailAdmin

В этом документе приведено описание всех доступных эндпоинтов API панели управления MailAdmin.

## Общая информация

- **Базовый URL**: `/api`
- **Формат данных**: JSON
- **Аутентификация**: Большинство эндпоинтов требуют передачи JWT токена в заголовке `Authorization`.
  Формат: `Authorization: Bearer <token>`

---

## 1. Аутентификация (`/api/auth`)

### POST `/api/auth/login`
Аутентификация пользователя и получение токена.

- **Аутентификация**: Не требуется.
- **Тело запроса**:
  ```json
  {
    "username": "admin@example.com",
    "password": "your_password"
  }
  ```
- **Успешный ответ (200 OK)**:
  ```json
  {
    "access_token": "eyJhbGciOi...",
    "user": {
      "username": "admin@example.com",
      "superadmin": true
    }
  }
  ```
  *Примечание*: Также устанавливается HttpOnly Cookie `refreshToken`.

### POST `/api/auth/refresh`
Обновление Access Token с использованием Refresh Token.

- **Аутентификация**: Использует Cookie `refreshToken`.
- **Успешный ответ (200 OK)**:
  ```json
  {
    "access_token": "eyJhbGciOi..."
  }
  ```

### POST `/api/auth/logout`
Выход из системы.

- **Аутентификация**: Не требуется. Очищает куку `refreshToken`.
- **Успешный ответ**: `200 OK` (без тела).

### GET `/api/auth/me`
Получение информации о текущем пользователе.

- **Аутентификация**: Требуется JWT.
- **Успешный ответ (200 OK)**: Данные пользователя (Claims).

### POST `/api/auth/change-password`
Смена пароля текущего пользователя.

- **Аутентификация**: Требуется JWT.
- **Тело запроса**:
  ```json
  {
    "new_password": "new_secure_password"
  }
  ```
- **Успешный ответ (200 OK)**:
  ```json
  {
    "message": "password changed successfully"
  }
  ```

---

## 2. Управление администраторами (`/api/admins`)
*Доступно только для SuperAdmin.*

### GET `/api/admins`
Получение списка всех администраторов.

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Успешный ответ (200 OK)**: Массив объектов администраторов.

### GET `/api/admins/:username`
Получение деталей конкретного администратора и управляемых им доменов.

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Успешный ответ (200 OK)**:
  ```json
  {
    "admin": { ... },
    "domains": ["example.com", "test.com"]
  }
  ```

### POST `/api/admins`
Создание нового администратора.

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Тело запроса**:
  ```json
  {
    "username": "newadmin@example.com",
    "password": "secure_password",
    "superadmin": false,
    "active": true,
    "domains": ["example.com"]
  }
  ```
- **Успешный ответ (201 Created)**: Созданный объект администратора.

### PUT `/api/admins/:username`
Редактирование администратора.

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Тело запроса**:
  ```json
  {
    "password": "optional_new_password",
    "active": true,
    "superadmin": false,
    "phone": "+123456789",
    "email_other": "backup@gmail.com",
    "domains": ["example.com", "newdomain.com"]
  }
  ```
- **Успешный ответ**: `200 OK` (без тела).

### DELETE `/api/admins/:username`
Удаление администратора.

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Успешный ответ**: `204 No Content`.

---

## 3. Управление доменами (`/api/domains`)

### GET `/api/domains`
Получение списка доменов с их статистикой.

- **Аутентификация**: Требуется JWT.
- **Параметры строки запроса (Query)**:
  - `search` (string, optional) — поиск по имени или описанию.
  - `active` (bool, optional) — фильтр по статусу (`true`/`false`).
- **Успешный ответ (200 OK)**:
  ```json
  [
    {
      "domain": "example.com",
      "description": "Основной домен",
      "aliases": 10,
      "mailboxes": 5,
      "maxquota": 10240,
      "quota": 2048,
      "transport": "virtual",
      "backupmx": false,
      "active": true,
      "mailboxes_count": 3,
      "aliases_count": 2,
      "quota_used": 1500
    }
  ]
  ```

### POST `/api/domains`
Создание нового домена.
*Примечание: Автоматически создаются RFC-алиасы (postmaster, abuse, hostmaster).*

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Тело запроса**:
  ```json
  {
    "domain": "newdomain.com",
    "description": "Описание",
    "aliases": 0,
    "mailboxes": 0,
    "maxquota": 0,
    "quota": 0,
    "transport": "virtual",
    "backupmx": false,
    "active": true
  }
  ```
- **Успешный ответ (201 Created)**: Созданный объект домена.

### PUT `/api/domains/:id`
Редактирование домена.

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Тело запроса**: Те же поля, что и при создании (кроме `domain`).
- **Успешный ответ (200 OK)**: Обновленный объект домена.

### DELETE `/api/domains/:id`
Каскадное удаление домена и всех связанных с ним ящиков, алиасов и настроек.

- **Аутентификация**: Требуется JWT (SuperAdmin).
- **Успешный ответ**: `204 No Content`.

### GET `/api/domains/:id/dns`
Генерация рекомендуемых DNS-записей (MX, SPF, DKIM, DMARC) для домена.

- **Аутентификация**: Требуется JWT (Доступ к домену).
- **Успешный ответ (200 OK)**:
  ```json
  {
    "domain": "example.com",
    "spf": "v=spf1 ip4:1.2.3.4 mx a -all",
    "dkim": "v=DKIM1; k=rsa; p=MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA...",
    "dmarc": "v=DMARC1; p=quarantine; rua=mailto:postmaster@example.com"
  }
  ```

---

## 4. Управление почтовыми ящиками (`/api/mailboxes`)

### GET `/api/mailboxes`
Получение списка ящиков.

- **Аутентификация**: Требуется JWT.
- **Параметры строки запроса (Query)**:
  - `domain` (string) — обязателен, если не указан `search`.
  - `search` (string, optional) — поиск по username или имени.
  - `page` (int, default 1).
  - `limit` (int, default 50).
  - `active` (bool, optional).
- **Заголовки ответа**: `X-Total-Count` — общее количество.
- **Успешный ответ (200 OK)**: Массив объектов `Mailbox` с полями `quota_used` и `messages`.

### POST `/api/mailboxes`
Создание почтового ящика.
*Примечание: Автоматически создается зеркальный алиас.*

- **Аутентификация**: Требуется JWT (Доступ к домену).
- **Тело запроса**:
  ```json
  {
    "username": "user@example.com",
    "password": "secure_password",
    "name": "Иван Иванов",
    "quota": 1024,
    "active": true,
    "phone": "+123456789",
    "email_other": "backup@gmail.com"
  }
  ```
- **Успешный ответ (201 Created)**: Созданный объект.

### PUT `/api/mailboxes/:username`
Редактирование ящика.

- **Аутентификация**: Требуется JWT (Доступ к домену).
- **Тело запроса**:
  ```json
  {
    "password": "optional_new_password",
    "name": "Новое Имя",
    "quota": 2048,
    "active": true,
    "phone": "+123456789",
    "email_other": "backup@gmail.com"
  }
  ```
- **Успешный ответ (200 OK)**: Обновленный объект.

### DELETE `/api/mailboxes/:username`
Удаление ящика и связанных алиасов/автоответчиков.

- **Аутентификация**: Требуется JWT (Доступ к домену).
- **Успешный ответ**: `204 No Content`.

### Массовые операции (Batch)

#### POST `/api/mailboxes/batch/create`
Массовое создание ящиков со стандартным паролем.
- **Тело запроса**:
  ```json
  {
    "domain": "example.com",
    "prefixes": ["user1", "user2"],
    "password": "common_password",
    "quota": 1024,
    "active": true
  }
  ```
- **Ответ (201 Created)**: `{"created": 2}`

#### POST `/api/mailboxes/batch/delete`
Массовое удаление.
- **Тело запроса**: `{"usernames": ["user1@example.com", "user2@example.com"]}`
- **Ответ**: `204 No Content`

#### POST `/api/mailboxes/batch/status`
Массовое изменение статуса (активен/заблокирован).
- **Тело запроса**: `{"usernames": ["user1@example.com"], "active": false}`
- **Ответ**: `204 No Content`

### Дополнительные пароли (пароли приложений)

#### GET `/api/mailboxes/:username/app-passwords`
Получение списка дополнительных паролей ящика (хэш пароля не возвращается).
- **Аутентификация**: Требуется JWT (Доступ к домену) или API-токен со scope `mailboxes`.
- **Успешный ответ (200 OK)**:
  ```json
  [
    {
      "id": 1,
      "label": "1С",
      "active": true,
      "created_at": "2026-12-16T12:00:00Z",
      "updated_at": "2026-12-16T12:00:00Z"
    }
  ]
  ```
  Если дополнительных паролей нет, возвращается `200 OK` с пустым массивом `[]`.

#### POST `/api/mailboxes/:username/app-passwords`
Создание нового дополнительного пароля приложения для ящика. Пароль хэшируется строго в чистом виде SHA512-CRYPT (`$6$...` без префикса `{SHA512-CRYPT}`).
- **Аутентификация**: Требуется JWT (Доступ к домену) или API-токен со scope `mailboxes`.
- **Тело запроса**:
  ```json
  {
    "password": "app_secure_password",
    "label": "1С",
    "active": true
  }
  ```
  `password` обязателен и не может быть пустым; `label` опционален (до 100 символов); `active` опционален (по умолчанию `true`).
- **Успешный ответ (201 Created)**: Созданный объект (без хэша пароля).

#### PATCH `/api/mailboxes/:username/app-passwords/:id/status`
Переключение активности конкретного дополнительного пароля по `id` без смены пароля.
- **Аутентификация**: Требуется JWT (Доступ к домену) или API-токен со scope `mailboxes`.
- **Тело запроса**: `{"active": false}`
- **Успешный ответ (200 OK)**: Обновлённый объект (без хэша пароля).

#### DELETE `/api/mailboxes/:username/app-passwords/:id`
Удаление конкретного дополнительного пароля ящика по `id`.
- **Аутентификация**: Требуется JWT (Доступ к домену) или API-токен со scope `mailboxes`.
- **Успешный ответ**: `204 No Content`.

---

## 5. Управление алиасами (`/api/aliases`)

### GET `/api/aliases`
Список алиасов пересылки.

- **Аутентификация**: Требуется JWT.
- **Параметры Query**: `domain`, `search`, `page`, `limit`.

### POST `/api/aliases`
Создание алиаса.
- **Тело**: `{"address": "info@example.com", "goto": "user@example.com,boss@example.com", "domain": "example.com", "active": true}`
- **Ответ**: `201 Created`.

### PUT `/api/aliases/:address`
Редактирование.
- **Тело**: `{"goto": "new@example.com", "active": true}`

### DELETE `/api/aliases/:address`
Удаление.

### POST `/api/aliases/batch/import`
Массовый импорт рассылок (алиасов).
- **Тело запроса**:
  ```json
  {
    "default_domain": "example.com",
    "default_active": true,
    "existing_mode": "skip",
    "items": [
      {
        "address": "sales@example.com",
        "goto": ["user1@example.com", "user2@example.com"]
      }
    ]
  }
  ```
  `existing_mode`: `skip` (пропустить существующие), `merge` (объединить получателей без дубликатов), `replace` (перезаписать список получателей).
- **Успешный ответ (200 OK)**: `{"created": 1, "updated": 0, "skipped": 0, "failed": 0, "results": [...]}`.

### Алиасы Доменов (`/api/aliases/domain-aliases`)
*Только для SuperAdmin.*
- `GET /api/aliases/domain-aliases?domain=...`
- `POST /api/aliases/domain-aliases` (Тело: `AliasDomain` объект)
- `DELETE /api/aliases/domain-aliases/:alias_domain`

---

## 6. Логи и статистика

### GET `/api/logs`
Просмотр логов аудита действий администраторов.
- **Параметры**: `page`, `limit` (max 500), `domain`.

### GET `/api/stats/dashboard`
Сводная статистика для главной страницы (кол-во доменов, ящиков, занятая квота, последние логи).

---

## 7. Системный мониторинг (`/api/system`)
*Доступно только для SuperAdmin.*

- `GET /api/system/health` — Статус RAM, CPU, Диска, сервисов (Postfix, Dovecot, MySQL и др.).
- `GET /api/system/queue` — Просмотр почтовой очереди Postfix.
- `POST /api/system/queue/flush` — Принудительная отправка очереди.
- `DELETE /api/system/queue/:id` — Удаление письма из очереди (`id` или `all`).
- `GET /api/system/logs?lines=200&search=...` — Просмотр системных логов `/var/log/mail.log`.
- `GET /api/system/fail2ban` — Список забаненных IP.
- `DELETE /api/system/fail2ban/unban?ip=...&jail=...` — Разбан IP.

---

## 8. Инструменты и Автоответчик

- `GET /api/tools/check-mx/:domain` — Быстрая проверка MX-записей.
- `POST /api/tools/send-email` — Отправка тестового письма.
- `POST /api/tools/broadcast` — Рассылка объявлений по всем ящикам домена.

### Автоответчик (Vacation)
- `GET /api/mailboxes/:username/vacation`
- `PUT /api/mailboxes/:username/vacation`
  - Тело: `{"subject": "...", "body": "...", "active": true, "activefrom": "...", "activeuntil": "...", "interval_time": 1}`

---

## 9. Sieve-фильтры (`/api/sieve`)

- `GET /api/sieve/:username` — Получение правил (в т.ч. `GLOBAL` для суперадмина).
- `POST /api/sieve/:username` — Сохранение правил (JSON).
- `POST /api/sieve/:username/import` — Импорт сырого `.sieve` файла с сервера в веб-интерфейс.

---

## 10. API-токены (`/api/system/api-tokens`)
*Управление токенами доступно только для SuperAdmin (или API-токена со scope `all`).*

API-токены передаются в заголовке `Authorization: Bearer ma_tk_...`.

### Эндпоинты
- `GET /api/system/api-tokens` — Список всех токенов (значения токенов маскируются).
- `POST /api/system/api-tokens` — Создание нового токена. Полный токен возвращается один раз в ответе.
  - Тело запроса:
    ```json
    {
      "description": "Интеграция 1С",
      "scopes": ["mailboxes", "aliases"]
    }
    ```
    *(Также поддерживается строковый формат `"scope": "mailboxes,aliases"` для обратной совместимости.)*
- `DELETE /api/system/api-tokens/:id` — Удаление токена.

### Доступные права (`scope`)
Одному токену можно назначить несколько `scope` (в БД хранятся через запятую).

| Scope | Описание | Доступные эндпоинты |
|---|---|---|
| `mailbox:password` | Только смена пароля ящика (например, для SnappyMail) | `PATCH /api/mailboxes/:username/password` |
| `mailboxes` | Полное управление почтовыми ящиками (чтение, создание, изменение, удаление, пакетные операции, смена пароля) | `/api/mailboxes/*` (кроме `/vacation`) |
| `aliases` | Полное управление алиасами и алиасами доменов | `/api/aliases/*`, `/api/aliases/domain-aliases/*` |
| `domains` | Полное управление доменами и DNS-проверкой | `/api/domains/*` |
| `all` | Полный доступ (эквивалентен SuperAdmin) | Все эндпоинты API |
