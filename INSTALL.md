# Инструкция по установке MailAdmin

**MailAdmin** — современная панель управления почтовым сервером на базе связки Postfix + MariaDB (совместима со схемой данных PostfixAdmin).

Данный документ содержит инструкции по развертыванию панели как внутри Docker-контейнера, так и в виде классического системного сервиса.

---

## Вариант 1. Автоматическая установка (Standalone, рекомендуемый)

Для быстрой нативной установки (без Docker и без Cron) выполните команду на сервере от имени `root`:

```bash
curl -sSL https://raw.githubusercontent.com/kirpicheff/mailadmin/main/install.sh | bash
```

**Требования:** установленные `git`, `go`, `node` и `npm`, а также настроенный веб-сервер (например, Nginx).

Этот скрипт:
1. Проверит наличие зависимостей (`git`, `go`, `node`, `npm`) и клонирует репозиторий в `/opt/mailadmin`.
2. Создаст системного пользователя и группу `mailadmin`, а также директорию для IPC-сокета `/var/run/mailadmin`.
3. Интерактивно создаст конфигурационный файл `/opt/mailadmin/backend/.env` (если его ещё нет): `DB_DSN`, `JWT_SECRET`, `LISTEN_ADDR` и `WEB_BASE_PATH`.
4. Зарегистрирует и включит системные службы `systemd` (`mailadmin-agent` и `mailadmin-web`).
5. Соберёт Go-бэкенд (`/opt/mailadmin/mailadmin-bin`) и Vue-фронтенд (`/opt/mailadmin/frontend/dist` с учётом указанного `WEB_BASE_PATH`), после чего запустит обе службы.

> [!NOTE]
> После завершения установки настройте Nginx, указав путь к статическим файлам `/opt/mailadmin/frontend/dist` и проксирование API на порт бэкенда (см. Шаг 4 в разделе «Вариант 3. Ручная установка (Standalone)»).
> Для последующего обновления MailAdmin до последней версии достаточно повторно запустить `install.sh` (или `/opt/mailadmin/install.sh`).

---

## Вариант 2. Ручная установка через Docker Compose

### Шаг 1. Настройка окружения

В корневой директории проекта находится файл `docker-compose.yml`. Отредактируйте его параметры при необходимости:

```yaml
version: '3.8'

services:
  mailadmin:
    build: .
    container_name: mailadmin
    restart: always
    ports:
      - "8081:80" # Внешний порт панели
    environment:
      - DB_DSN=postfix:password@tcp(127.0.0.1:3306)/postfix?charset=utf8mb4&parseTime=True&loc=Local
      - JWT_SECRET=your_secure_random_jwt_secret_key_here
      - LISTEN_ADDR=:8080
    volumes:
      - /var/log/mail.log:/var/log/mail.log:ro
      - /data/mail:/data/mail
      - /data/sieve:/data/sieve
```

Обязательно обновите данные для подключения к БД (`DB_DSN`) и задайте безопасный `JWT_SECRET`.

### Шаг 2. Запуск

Выполните команду для сборки и старта:

```bash
docker compose up -d --build
```

После этого панель будет доступна по адресу `http://ваш-ip:8081`.

> [!IMPORTANT]
> **Особенности работы в Docker:**
> Агент внутри контейнера использует команды `postqueue`, `postsuper` и `fail2ban-client` для управления системой. В стандартном `Dockerfile` эти утилиты не предустановлены для уменьшения размера образа. 
> Если вы планируете полноценно управлять очередью и банами из Docker-контейнера, вам необходимо:
> 1. Либо доустановить их в `Dockerfile` (через `apk add postfix fail2ban`).
> 2. Либо пробросить бинарники и сокеты управления с хост-машины через `volumes`.


---

## Вариант 3. Ручная установка (Standalone)

Если почтовый сервер работает прямо на хост-машине (без Docker).

### Требования
* **Go** версии 1.20 или выше
* **Node.js** версии 16+ и пакетный менеджер **npm**
* Настроенный веб-сервер **Nginx**

### Шаг 1. Клонирование репозитория
```bash
git clone https://github.com/kirpicheff/mailadmin.git
cd mailadmin
```

### Шаг 2. Настройка и сборка бэкенда
1. Перейдите в директорию бэкенда:
   ```bash
   cd backend
   ```
2. Создайте и отредактируйте файл `.env`:
   ```bash
   cp .env.example .env  # при наличии, или создайте вручную
   ```
   **Параметры `.env`:**
   * `DB_DSN`: строка подключения к БД (например, `postfix:password@tcp(127.0.0.1:3306)/postfix`)
   * `JWT_SECRET`: секретная строка для подписи токенов
   * `LISTEN_ADDR`: порт прослушивания (по умолчанию `:8080`)

3. Скомпилируйте приложение:
   ```bash
   go mod tidy
   go build -o mailadmin-bin ./main.go
   ```

4. Настройте системные службы `systemd` для автозапуска. Архитектура MailAdmin предполагает разделение на привилегированного агента и обычный веб-узел.

**Подготовка пользователя и прав:**
```bash
# Создание пользователя для веб-узла
sudo useradd -r -s /bin/false -G adm,mail,dovecot mailadmin
# Создание директории для IPC-сокета
sudo mkdir -p /var/run/mailadmin
sudo chown root:mailadmin /var/run/mailadmin
sudo chmod 770 /var/run/mailadmin
```

**Агент (MailAdmin Agent — работает от root):**
Создайте `/etc/systemd/system/mailadmin-agent.service`:
```ini
[Unit]
Description=MailAdmin Agent (Privileged)
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=/opt/mailadmin/backend
ExecStart=/opt/mailadmin/backend/mailadmin-bin --agent
Restart=always

[Install]
WantedBy=multi-user.target
```

**Веб-узел (MailAdmin Web — работает от mailadmin):**
Создайте `/etc/systemd/system/mailadmin-web.service`:
```ini
[Unit]
Description=MailAdmin Web (Unprivileged)
After=network.target mariadb.service mailadmin-agent.service
Requires=mailadmin-agent.service

[Service]
Type=simple
User=mailadmin
WorkingDirectory=/opt/mailadmin/backend
ExecStart=/opt/mailadmin/backend/mailadmin-bin --web
Restart=always
EnvironmentFile=/opt/mailadmin/backend/.env

[Install]
WantedBy=multi-user.target
```

После создания файлов выполните:
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now mailadmin-agent mailadmin-web
```

### Шаг 3. Сборка фронтенда
1. Перейдите в папку фронтенда:
   ```bash
   cd ../frontend
   ```
2. Установите зависимости и соберите статику:
   ```bash
   npm install
   # Сборка в подкаталог /mailadmin/
   VITE_API_URL=/mailadmin/api npm run build -- --base=/mailadmin/
   ```
   Готовые файлы появятся в директории `frontend/dist`.

### Шаг 4. Настройка Nginx

Для корректной работы объединяем статику и API через Reverse Proxy:

```nginx
server {
    listen 9999 ssl;
    server_name mail.example.com;

    # SSL настройки опущены...

    # Статические файлы панели MailAdmin
    location /mailadmin {
        alias /var/www/mailadmin;
        index index.html;
        try_files $uri $uri/ /mailadmin/index.html;
    }

    # API Бэкенда (Go)
    location /mailadmin/api/ {
        proxy_pass http://127.0.0.1:8080/api/;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

После перезапуска Nginx панель станет доступна по адресу `https://ваш-домен:9999/mailadmin/`.
