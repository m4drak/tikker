# tikker – specyfikacja (MVP)

Bramka SMS oparta o urządzenia MikroTik (RouterOS 7) z modemem LTE/5G i kartą SIM.
Licencja: GNU GPL v3.0. Decyzja architektoniczna: [ADR 0001](adr/0001-architektura.md).

Oznaczenie **[WERYFIKACJA]** oznacza założenie o zachowaniu RouterOS, które trzeba potwierdzić
na sprzęcie w zadaniu T00 (patrz [PLAN.md](PLAN.md)) przed implementacją zależnego kodu.

---

## 1. Cel i zakres

### 1.1 MVP
- Wysyłanie SMS przez REST API z trwałą kolejką, ponowieniami, limitami szybkości i statusami.
- Odbieranie SMS: polling skrzynki routera, zapis w bazie, usunięcie z routera.
- Obsługa wielu urządzeń i kanałów (kanał = urządzenie + port LTE).
- Panel WWW: logowanie, pulpit, wysyłka, historia wiadomości, urządzenia, tokeny API, użytkownicy.
- Dwa tryby wdrożenia tego samego obrazu: **na MikroTiku** (container) i **na serwerze**.

### 1.2 Poza MVP (backlog)
Konektor `agent` (pull, CGNAT), webhooki, PostgreSQL, bramka e-mail↔SMS, CLI, metryki Prometheus,
raporty doręczenia, wielodzierżawność, szablony wiadomości, kampanie i harmonogramy.

---

## 2. Architektura

```
            klienci (REST, Bearer token)        przeglądarka (panel WWW)
                         │                                │
                ┌────────▼────────────────────────────────▼────────┐
                │                    tikker (Go)                   │
                │  HTTP: /api/v1/*  |  /ui/*  |  /healthz          │
                │  ┌───────────┐ ┌──────────────┐ ┌─────────────┐  │
                │  │ Auth      │ │ Message svc  │ │ Device svc  │  │
                │  └───────────┘ └──────┬───────┘ └──────┬──────┘  │
                │        ┌──────────────▼─────────┐      │         │
                │        │ Queue / Dispatcher     │      │         │
                │        │ (worker per kanał)     │      │         │
                │        └──────────┬─────────────┘      │         │
                │  ┌────────────────▼───────┐ ┌──────────▼───────┐ │
                │  │ Inbox poller           │ │ Health checker   │ │
                │  └────────────┬───────────┘ └──────────┬───────┘ │
                │        ┌──────▼─────────────────────────▼──┐     │
                │        │ Connector (interfejs)             │     │
                │        │  └─ routeros-rest (MVP)           │     │
                │        │  └─ agent (po MVP)                │     │
                │        └──────────────┬────────────────────┘     │
                │  Store: SQLite (/data/tikker.db)                 │
                └─────────────────────────┼────────────────────────┘
                         HTTPS REST API   │  (veth lokalnie lub LAN/VPN)
                ┌─────────────────────────▼────────────────────────┐
                │ MikroTik RouterOS 7: /tool sms send, /tool sms inbox │
                └──────────────────────────────────────────────────┘
```

### 2.1 Tryby wdrożenia

| | Kontener na MikroTiku | Serwer (Docker/Podman/systemd) |
|---|---|---|
| Urządzenia | 1 (lokalne), opcjonalnie kolejne przez sieć | wiele |
| Połączenie z API | `https://<IP bramy veth>` (np. 172.17.0.1) | LAN / VPN (WireGuard) |
| Wymagania | RouterOS 7 z pakietem `container`, arch. ARM/ARM64/x86, `device-mode container=yes`, nośnik na `/data` (zalecany USB/microSD) | dowolny Linux amd64/arm64/armv7 |
| CGNAT | nie dotyczy | VPN (MVP) lub konektor `agent` (po MVP) |

Aplikacja nie wie, w którym trybie działa. Różni się tylko konfiguracja (adresy urządzeń, ścieżka `/data`).

### 2.2 Wymagania niefunkcjonalne
- Obraz `FROM scratch` lub distroless static. Rozmiar ≤ 25 MB (cel), proces działa jako użytkownik nie-root.
- Toolchain: `go.mod` deklaruje minimalną wersję Go (1.26), a wydania i obrazy budujemy aktualnym stabilnym
  Go (łatki bezpieczeństwa biblioteki standardowej). CI testuje obie wersje.
- Bez CGO: SQLite przez `modernc.org/sqlite`. Kompilacja skrośna na `amd64`, `arm64`, `arm/v7`.
- RSS w spoczynku ≤ 40 MB, przy 10 kanałach ≤ 64 MB.
- Mało zapisów na flash: WAL, batching, retencja i konfigurowalny `synchronous`.
  Brak zapisów przy pustym pollingu. Logi idą na stdout, nie do pliku.
- Rootfs tylko do odczytu, jedyny zapisywalny katalog to `/data`.
- Łagodne zamknięcie (SIGTERM): dokończenie bieżących wysyłek (timeout), zwolnienie dzierżaw.

---

## 3. Integracja z RouterOS

### 3.1 Wymagania po stronie routera
- RouterOS ≥ 7.16 (robocze minimum wg T00: m.in. `polling` w `/tool sms`) [WERYFIKACJA].
- Włączona usługa `www-ssl` (zalecana) albo `www`, z ograniczeniem `address=` do IP tikkera / podsieci veth.
- `/tool sms set port=lte1 receive-enabled=yes`.
- Dedykowany użytkownik i grupa z minimalnymi politykami: `api`, `rest-api`, `read`, `write`, `test`
  (T00: `test` jest potrzebne do `/tool sms send`, `write` do usuwania ze skrzynki). RouterOS buforuje poświadczenia
  REST ok. 10 min, a restart `www-ssl` tego nie czyści.
- Zalecane: `/tool sms set auto-erase=yes`, jeśli wersja ma ten parametr (7.24.2 go nie ma i przy pełnej karcie sama
  usuwa najstarszy SMS); przy modemach MBIM także `remove-sent-sms-after-send=yes` (wysłane SMS zapełniają SIM).
- Modem USB jako port szeregowy (bez interfejsu `lte`, np. hEX + Huawei w trybie „stick”, ADR 0005):
  `/tool sms set port=usb2 channel=<kanał SMS> receive-enabled=yes`, gdzie kanał SMS jest inny niż `data-channel`
  w `/interface ppp-client` [WERYFIKACJA T68].

Projekt dostarczy skrypt `deploy/routeros/setup.rsc`, który konfiguruje użytkownika, grupę, SMS, usługę oraz,
w trybie kontenerowym, `veth`, bridge, mount i kontener.

### 3.2 Wywołania API (konektor `routeros-rest`)
| Operacja | Wywołanie | Uwagi |
|---|---|---|
| Wysyłka | `POST /rest/tool/sms/send` `{"port":"lte1","phone-number":"+48…","message":"…"}` (wymagany `Content-Type: application/json`) | wg dokumentacji 7.25 tylko GSM-7 i ≤ 160 znaków, bez UCS-2 i wieloczęściowych; REST przerywa po 60 s; port modemu wyłączny [WERYFIKACJA: kody błędów, czas odpowiedzi] |
| Odczyt skrzynki | `GET /rest/tool/sms/inbox` | pola: `.id`, `phone`, `timestamp`, `type`, `message`, `pdu`; RouterOS nie skleja części i dekoduje jako GSM-7, więc tikker dekoduje `pdu` sam [WERYFIKACJA: format timestamp i `pdu`] |
| Usunięcie | `DELETE /rest/tool/sms/inbox/{.id}` lub `POST /rest/tool/sms/inbox/remove` | |
| Zdrowie | `GET /rest/system/resource`, `GET /rest/interface/lte` (+ `monitor` jednorazowo) | sygnał, operator, stan rejestracji |
| Port szeregowy (ADR 0005) | `GET /rest/port`, `GET /rest/interface/ppp-client`; wysyłka z `"channel":"<n>"` | rodzaj portu wykrywa konektor; bez `ppp-client info` (opcja `SerialInfo`) stan rejestracji nieznany [WERYFIKACJA T68] |

Interfejs konektora: `internal/connector/connector.go` (źródło prawdy). Jedna instancja na urządzenie, tworzona przez
`Registry` wg `Device.Connector` (`routeros-rest`, po MVP `agent`). Metody: `Send(OutboundSMS)` (z `MessageID`,
potrzebnym konektorowi `agent` do deduplikacji), `FetchInbox`, `DeleteInbox`, `Health`, `Probe` (wersja RouterOS,
płytka, TLS z odciskiem, porty LTE) i `Close`. Konektor deklaruje swoje możliwości (UCS-2, maks. liczba segmentów),
a warstwa `internal/sms` dobiera do nich kodowanie, transliterację i strategię długich wiadomości.

Klient REST: timeout ≥ 65 s, jedna wysyłka naraz na port, osobny użytkownik RouterOS na instancję tikkera
(RouterOS kolejkuje żądania jednego użytkownika).

Błędy (`domain.ConnectorError`) klasyfikujemy jako `Transient` (sieć, timeout, 5xx, modem zajęty) → ponowienie,
`Permanent` (zły numer, 4xx walidacji) → `failed`, `Auth` (401/403) → kanał `degraded` i alert w UI.
Błąd niesklasyfikowany jest traktowany jak `Transient`. Błąd niejednoznaczny (timeout po wysłaniu żądania)
ustawia na wiadomości flagę `possible_duplicate`.

### 3.3 TLS do routera
Domyślnie weryfikacja certyfikatu. Opcje per urządzenie: własny CA (PEM), przypięcie odcisku SHA-256
(przydatne dla certyfikatu self-signed z RouterOS) albo jawne `insecure_skip_verify` z ostrzeżeniem w UI.
W trybie kontenerowym dopuszczalne jest HTTP wyłącznie na adresie veth (oznaczone w UI).

---

## 4. Model domeny i dane

### 4.1 Encje
- **User**: `id`, `username`, `password_hash` (argon2id), `role` (`admin`|`operator`|`viewer`), `created_at`, `disabled`.
- **APIToken**: `id`, `user_id`, `name`, `prefix`, `hash` (SHA-256 z sekretu), `scopes` (`sms:send`, `sms:read`, `admin`), `expires_at`, `last_used_at`.
  Token pokazywany jest tylko raz, w formacie `tkr_<prefix>_<secret>`.
- **Device**: `id`, `name`, `connector` (domyślnie `routeros-rest`), `base_url`, `username`, `password_enc` (AES-256-GCM),
  `tls_mode` (`verify`|`ca`|`fingerprint`|`insecure`), `ca_pem`, `fingerprint`, `enabled`, `created_at`.
- **Channel**: `id`, `device_id`, `port` (np. `lte1` albo port szeregowy `usb2`), `modem_channel` (kanał modemu
  szeregowego 0–15 albo `null` = domyślny z `/tool sms`; ADR 0005), `name`, `tags[]`, `rate_per_min`, `max_segments`, `transliterate`, `enabled`,
  `state` (`ok`|`degraded`|`down`|`disabled`), `state_reason`, `last_health_at`, `signal` (`{rssi, rsrp, rsrq, sinr}`, nullable),
  `operator`. `queue_depth` jest wyliczane.
- **Message**: `id` (ULID), `direction` (`out`|`in`), `channel_id` (nullable do czasu przydzielenia przez routing),
  `peer` (E.164), `body` (pusty po retencji), `encoding` (`gsm7`|`ucs2`), `segments`, `status`, `attempts`, `next_attempt_at`,
  `lease_until`, `last_error`, `possible_duplicate`, `tags[]`, `expires_at`, `client_ref`,
  `created_by` (`user:<id>`|`token:<id>`, puste dla `in`), `created_at`, `sent_at`, `received_at`, `dedup_hash` (dla `in`).
  Wiadomości przychodzące mają status `received`.
- **IdempotencyRecord**: (`created_by`, `key`) → hash żądania, ID wiadomości, `created_at`. Ważny 24 h.
- **AuditLog**: `id`, `actor`, `action`, `target`, `meta` (JSON), `at`.

### 4.2 Statusy wiadomości wychodzących
```
queued ──(dispatcher bierze dzierżawę)──► sending ──ok──► sent
   ▲                                         │
   └──── błąd Transient, attempts < max ─────┤
                                             ├─ błąd Permanent / attempts ≥ max ──► failed
queued ──(DELETE przez API/UI)──► cancelled
```
- `sent` oznacza, że RouterOS przyjął wiadomość do wysłania. MVP nie ma raportów doręczenia.
- Ponowienia: wykładniczy backoff 30 s, 2 min, 8 min, 30 min (mnożnik 4, limit 30 min), jitter ±20%, domyślnie `max_attempts=5`.
- Przekroczenie `expires_at` → `failed`, `last_error` zaczyna się od `expired`.
- Dzierżawa (`lease_until`) chroni przed podwójną wysyłką po awarii. Wygasła dzierżawa w stanie `sending`
  wraca do `queued` z flagą `possible_duplicate`, a po wyczerpaniu prób przechodzi w `failed`.
  `attempts` działa jak numer dzierżawy: worker ze starą dzierżawą nie nadpisze stanu (`ErrLeaseLost`).
  Gwarancja jest **at-least-once** (decyzja właściciela). Szczegóły: ADR 0002.
- Idempotencja: nagłówek `Idempotency-Key` (per token, 24 h). Ten sam klucz i treść zwracają pierwotną odpowiedź
  (te same wiadomości w bieżącym stanie; powtórzenie jest rozpoznawane przed walidacją),
  inna treść daje 422, równoległe żądanie w toku daje 409. Batch jest atomowy (jeden klucz na paczkę), ponad 100 pozycji daje 413.

### 4.3 Wiadomości przychodzące
- Poller per kanał co `inbox_poll_interval` (domyślnie 15 s).
- Algorytm: pobierz skrzynkę → zapisz w bazie w transakcji (dedup po `dedup_hash = sha256(device|port|phone|timestamp|message)`)
  → dopiero po commicie usuń z routera. Gwarancja at-least-once bez duplikatów w bazie.
- Dekodowanie pola `pdu` (UCS-2, nagłówek UDH) i sklejanie SMS wieloczęściowych po stronie tikkera, bo RouterOS
  tego nie robi [WERYFIKACJA zawartości `pdu`].
- Hash `dedup_hash` liczony jest per wpis skrzynki z surowych danych (`pdu`, a bez niego `message`). Części SMS wieloczęściowego
  trafiają do tabeli `inbound_parts` w tej samej transakcji (router je potem usuwa); po złożeniu zostają jako puste
  znaczniki (tombstones) na czas `PartRetention` (domyślnie 7 dni), żeby część dostarczona ponownie po nieudanym
  usunięciu nie zaczęła nowej wiadomości. Część bez kompletu po 24 h daje wiadomość z `last_error="incomplete: n/m parts"`.
  Pusty polling i duplikaty niczego nie zapisują.

### 4.4 Routing (wybór kanału)
Kolejność:
1. `channel_id` jawnie w żądaniu.
2. `tags` (kanały mające wszystkie tagi).
3. Domyślnie wszystkie aktywne kanały.

Routing odbywa się w chwili pobrania wiadomości przez worker kanału (pull, ADR 0002), a nie przy zapisie.
Wolny worker zdrowego kanału bierze najstarszą pasującą wiadomość, co daje efekt „najmniejszej kolejki”.
Wiadomość bez przypiętego kanału po ponowieniu może pójść innym kanałem.
Brak zdrowego kanału zostawia wiadomość w `queued` do skutku lub do `expires_at`, jeśli podano.

### 4.5 Limity
Każdy kanał ma token bucket `rate_per_min` (domyślnie 6/min) [WERYFIKACJA realnej przepustowości modemu],
pojedynczy worker i serializację wysyłek. Globalnie obowiązuje limit żądań API per token.

### 4.6 Numery i kodowanie
- Normalizacja do E.164 przez `github.com/nyaruka/phonenumbers` (MIT). `default_region` konfigurowalny (domyślnie `PL`).
  Krótkie numery i numery alfanumeryczne są dopuszczone, jeśli włączy je flaga `allow_short_numbers`.
- Licznik segmentów: GSM-7 (160/153, z rozszerzeniami liczonymi podwójnie) oraz UCS-2 (70/67).
- Opcja `transliterate` (per kanał): zamiana polskich znaków na ASCII. Domyślnie włączona, gdy konektor nie obsługuje UCS-2
  (dotyczy `routeros-rest` wg T00): pominięta w `POST /channels` jest ustalana przez serwer z `Capabilities` konektora
  urządzenia (brak UCS-2 lub nieznane możliwości → `true`), a odpowiedź zawsze podaje konkretną wartość. `max_segments` to limit, powyżej którego zwracamy 422: domyślnie 3, ale nie więcej
  niż pozwala konektor (dla `routeros-rest` 1, czyli 160 znaków GSM-7) [WERYFIKACJA].
- Gdy konektor nie wspiera wysyłki wieloczęściowej, strategia długich wiadomości jest konfigurowalna:
  `reject` (domyślnie), `split` (osobne wiadomości z prefiksem `(1/3)`, patrz §12 p. 3) lub `truncate`.
- Planer (`internal/sms.Plan`, T14): najpierw transliteracja (jeśli włączona), potem wybór kodowania.
  Prefiks `(i/N) ` wlicza się w limit części. Przy `split` suma segmentów wszystkich części podlega `max_segments`
  (twardy limit 999 części). Planer nigdy nie transliteruje sam: bez zgody i bez UCS-2 w konektorze zwraca błąd
  (`422`, kod `unsupported_characters`). Przy `Concatenation=false` jedna wysyłka to jeden SMS.
- Niekompletne SMS-y wieloczęściowe przychodzące są przechowywane do skompletowania i wygaszane po czasie (T16).

---

## 5. REST API (`/api/v1`)

Źródłem prawdy jest kontrakt OpenAPI 3.1 w `api/openapi.yaml`. Format JSON, błędy w RFC 9457 (`application/problem+json`).
Autoryzacja: `Authorization: Bearer tkr_…`. Paginacja kursorowa (`?cursor=&limit=`).

| Metoda i ścieżka | Zakres | Opis |
|---|---|---|
| `POST /messages` | `sms:send` | wyślij: `{to, body, channel_id?, tags?, client_ref?, expires_at?}` → 202 + `{messages: [...]}` (kilka przy `split`) |
| `POST /messages/batch` | `sms:send` | do 100 wiadomości → 202 + `{items: [{messages: [...]}, ...]}`, pozycja odpowiedzi = pozycja żądania |
| `GET /messages` | `sms:read` | filtry: `direction`, `status`, `peer`, `channel_id`, `since`, `until` |
| `GET /messages/{id}` | `sms:read` | szczegóły |
| `DELETE /messages/{id}` | `sms:send` | anuluj (tylko `queued`) |
| `GET /channels[/{id}]` | `sms:read` | kanały ze stanem |
| `POST/PATCH/DELETE /channels[/{id}]` | `admin` | zarządzanie kanałami (tagi, limity, transliteracja) |
| `GET/POST/PATCH/DELETE /devices[/{id}]` | `admin` | zarządzanie urządzeniami (hasło tylko do zapisu) |
| `POST /devices/{id}/test` | `admin` | test połączenia, wykrycie portów LTE |
| `GET/POST/DELETE /tokens[/{id}]` | `admin` | tokeny |
| `GET/POST/PATCH /users[/{id}]` | `admin` | użytkownicy |
| `GET /healthz`, `GET /readyz` | – | bez autoryzacji, bez szczegółów wrażliwych |

Ciało ponad limit rozmiaru daje 413 (`payload-too-large`), zła metoda na znanej ścieżce 405 z `Allow`.
Nagłówki `RateLimit-*` są wysyłane w odpowiedziach na uwierzytelnione żądania (nie na 401).
Zakres `admin` obejmuje `sms:read` i `sms:send`. Uprawnienia tokenu to część wspólna jego zakresów i roli właściciela
(viewer → read, operator → read + send). PATCH stosuje JSON Merge Patch (RFC 7396). Użytkowników się nie usuwa
(`disabled`), a ostatniego admina nie można wyłączyć (409).

---

## 6. Panel WWW

- Go `html/template` + **htmx** (0BSD) + **Pico CSS** (MIT), osadzone przez `go:embed`. Bez kroku budowania JS.
- Strony:
  - logowanie;
  - pulpit (kanały, sygnał, kolejka, ostatnie błędy);
  - wysyłka (licznik znaków i segmentów na żywo);
  - wiadomości (filtry, szczegóły, anulowanie);
  - urządzenia (dodaj / testuj / włącz / wyłącz, kanały);
  - tokeny (tworzenie z jednorazowym podglądem);
  - użytkownicy (admin);
  - dziennik audytu.
- Sesje: cookie `HttpOnly`, `Secure` (jeśli HTTPS), `SameSite=Lax`, ochrona CSRF (token w formularzach i nagłówkach htmx).
- Role: `viewer` (podgląd), `operator` (wysyłka i anulowanie), `admin` (wszystko).
- Język interfejsu: PL i EN (pliki tłumaczeń, wybór z `Accept-Language` lub ustawień użytkownika).
- Pierwsze uruchomienie: jeśli brak użytkowników, kreator tworzy admina (lub zmienna `TIKKER_ADMIN_PASSWORD`).
  Instancja osiągalna poza loopbackiem musi mieć ustawione **albo** `TIKKER_ADMIN_PASSWORD` (admin tworzony przy starcie),
  **albo** `TIKKER_SETUP_SECRET` (kreator wymaga sekretu) — inaczej konfiguracja jest odrzucana (F-01). W kreatorze sekret
  podaje się tylko raz, przy tworzeniu pierwszego admina.

---

## 7. Bezpieczeństwo

- Hasła: argon2id (`golang.org/x/crypto`), m=19 MiB, t=2, p=1 (OWASP), format PHC, maks. 2 równoległe hashowania
  (szczyt ok. 38 MiB RAM), rehash po zmianie parametrów. Hasło min. 12 znaków.
- Limit prób logowania w pamięci: per login 5 prób, potem 1/min; per IP 20 prób, potem 1/6 s (IPv6 per /64).
  Odpowiedź 429 z `Retry-After`. Brak różnicy czasowej między „brak użytkownika” a „złe hasło”.
- Sesje po stronie serwera (tabela `sessions`, w bazie tylko hash tokenu): 1 h bezczynności, 12 h bezwzględnie,
  cookie `__Host-tikker_session` przy HTTPS. Zmiana hasła, roli lub wyłączenie użytkownika kończy jego sesje.
- CSRF: token HMAC związany z sesją (formularze i nagłówek `X-CSRF-Token`) oraz `http.CrossOriginProtection`
  (Origin/Sec-Fetch-Site). API z tokenem Bearer nie wymaga CSRF.
- Tokeny API: `tkr_<8>_<32>` (ok. 190 bitów sekretu), w bazie SHA-256, porównanie w stałym czasie.
- Hasła do routerów szyfrowane AES-256-GCM kluczem z `TIKKER_SECRET_KEY` lub pliku `/data/secret.key`
  (generowanego przy pierwszym starcie z uprawnieniami 0600). Rotacja kluczy: po MVP.
- Tokeny API przechowywane wyłącznie jako hash. Porównania w stałym czasie.
- Nagłówki bezpieczeństwa (CSP bez `unsafe-inline`, `X-Frame-Options`, `Referrer-Policy`).
- Dziennik audytu obejmuje logowania, zmiany urządzeń, tokenów i użytkowników oraz wysyłki z UI.
- Brak treści SMS w logach aplikacji (domyślnie). Numery w logach są maskowane.
- Retencja treści wiadomości jest konfigurowalna (domyślnie 90 dni), co wspiera zgodność z RODO.
- Wbudowany serwer HTTPS jest opcjonalny (certyfikat z pliku). Zalecany reverse proxy.
- Model zagrożeń i przegląd bezpieczeństwa: zadanie T50.

---

## 8. Konfiguracja

Zmienne środowiskowe `TIKKER_*` i opcjonalny `/data/config.yaml` (env ma pierwszeństwo).
Urządzenia i kanały są przechowywane w bazie (zarządzane z UI/API), opcjonalnie zasiewane z YAML.

| Klucz | Domyślnie | Opis |
|---|---|---|
| `TIKKER_LISTEN` | `:8080` | adres HTTP |
| `TIKKER_DATA_DIR` | `/data` | baza, klucz |
| `TIKKER_SECRET_KEY` | – | klucz szyfrujący (base64, 32 B) |
| `TIKKER_BASE_URL` | – | publiczny URL (cookies, linki) |
| `TIKKER_DEFAULT_REGION` | `PL` | region numerów |
| `TIKKER_INBOX_POLL_INTERVAL` | `15s` | |
| `TIKKER_HEALTH_INTERVAL` | `60s` | |
| `TIKKER_RETENTION` | `2160h` | retencja treści |
| `TIKKER_LOG_LEVEL` / `TIKKER_LOG_FORMAT` | `info` / `json` | `log/slog` |
| `TIKKER_SQLITE_SYNCHRONOUS` | `NORMAL` | kompromis zużycie flash / trwałość |
| `TIKKER_CONFIG` | – | ścieżka pliku YAML (flaga `--config` ma pierwszeństwo); domyślnie `$TIKKER_DATA_DIR/config.yaml`, opcjonalny |
| `TIKKER_ALLOW_SHORT_NUMBERS` | `false` | dopuszcza numery krótkie i alfanumeryczne (§4.6) |
| `TIKKER_LONG_MESSAGE_STRATEGY` | `reject` | `reject` / `split` / `truncate` dla długich wiadomości (§4.6) |
| `TIKKER_RETRY_MAX_ATTEMPTS` | `5` | łączna liczba prób wysyłki, z pierwszą (§4.2) |
| `TIKKER_RETRY_BASE` | `30s` | opóźnienie nominalne po pierwszej porażce (§4.2) |
| `TIKKER_RETRY_FACTOR` | `4` | mnożnik wykładniczego backoffu (§4.2) |
| `TIKKER_RETRY_MAX` | `30m` | limit opóźnienia nominalnego (§4.2) |
| `TIKKER_RETRY_JITTER` | `0.2` | względny rozrzut opóźnienia, w [0, 1) (§4.2) |
| `TIKKER_TLS_CERT_FILE` / `TIKKER_TLS_KEY_FILE` | – | certyfikat i klucz wbudowanego HTTPS (§7); ustawiane razem |
| `TIKKER_ADMIN_PASSWORD` | – | hasło admina tworzonego przy pierwszym starcie (§6), min. 12 znaków |
| `TIKKER_SETUP_SECRET` | – | sekret kreatora `/setup` (§6), min. 12 znaków; wymagany przy pustym `TIKKER_ADMIN_PASSWORD` i nasłuchu poza loopbackiem |
| `TIKKER_TRUSTED_PROXIES` | – | reverse proxy (IP lub CIDR, po przecinku), którym wierzymy w `X-Forwarded-For` (limity logowania, audyt) |
| `TIKKER_TRUSTED_ORIGINS` | – | dodatkowe originy (`scheme://host[:port]`, po przecinku) dla ochrony CSRF panelu, poza `TIKKER_BASE_URL` |
| `TIKKER_SESSION_IDLE_TIMEOUT` / `TIKKER_SESSION_ABSOLUTE_TIMEOUT` | `1h` / `12h` | limity sesji panelu (§7); bezwzględny ≥ bezczynności |
| `TIKKER_ALLOWED_HTTP_HOSTS` | – | hosty urządzeń (IP, CIDR lub nazwa, po przecinku) dostępne przez `http://` (§3.3, np. podsieć veth w trybie kontenerowym); domyślnie tylko `https://` |
| `TIKKER_API_RATE_LIMIT` | `120` | limit żądań API na token na minutę (§4.5); `0` wyłącza |
| `TIKKER_PASSWORD_HASH_CONCURRENCY` | `2` | ile hashowań argon2id równolegle (§7); `1` w trybie kontenerowym aby ograniczyć szczyt pamięci (F-05) |
| `TIKKER_SHUTDOWN_TIMEOUT` | `30s` | czas na łagodne zamknięcie: dokończenie żądań HTTP i bieżących wysyłek (§2.2) |
| `TIKKER_MAIL_GATEWAY_*` | wyłączone | bramka e-mail → SMS (serwer SMTP, ADR 0004): `ENABLED`, `LISTEN` (`:2525`), `DOMAIN`, `HOSTNAME`, `TLS_MODE` (`starttls`/`tls`/`none` tylko loopback), `TLS_CERT_FILE`, `TLS_KEY_FILE`, `MAX_MESSAGE_SIZE` (`65536`), `MAX_RECIPIENTS` (`10`), `MAX_CONNECTIONS` (`20`), `MAX_CONNECTIONS_PER_IP` (`3`), `MAX_SESSION_DURATION` (`10m`), `MAX_MESSAGES_PER_SESSION` (`100`), `COMMAND_TIMEOUT` (`1m`), `DATA_TIMEOUT` (`5m`), `BODY` (`text`/`subject_text`); opis: `docs/email-gateway.md` |
| `TIKKER_MAIL_NOTIFY_*` | wyłączone | SMS przychodzące → e-mail przez przekaźnik SMTP: `ENABLED`, `SMTP_HOST`, `SMTP_PORT` (`587`), `TLS_MODE` (`starttls`/`tls`/`none` tylko loopback), `USERNAME`, `PASSWORD`, `PASSWORD_FILE`, `FROM`, `TO` (po przecinku), `TIMEOUT` (`30s`), `MAX_AGE` (`72h`), `MAX_PER_HOUR` (`60`, `0` = bez limitu); opis: `docs/email-gateway.md` |

---

## 9. Struktura repozytorium

```
cmd/tikker/               main
internal/config/          konfiguracja
internal/clock/           zegar (systemowy i fałszywy do testów)
internal/store/           interfejsy repozytoriów
internal/store/sqlite/    implementacja SQLite, migracje (embed)
internal/domain/          encje, statusy, błędy
internal/connector/       interfejs + routeros/ (REST klient), fake/ (testy)
internal/sms/             kodowanie GSM-7/UCS-2, segmentacja, transliteracja, numery
internal/queue/           dispatcher, workery, rate limit, retry
internal/inbox/           poller
internal/health/          health checker kanałów
internal/auth/            użytkownicy, sesje, tokeny, CSRF
internal/api/             handlery REST (/api/v1)
internal/web/             panel WWW (templates/, static/, i18n/)
internal/secrets/         AES-GCM
internal/mailgw/          bramka e-mail → SMS: serwer SMTP submission (opcjonalny, ADR 0004)
internal/mailnotify/      SMS przychodzące → e-mail przez przekaźnik SMTP (opcjonalne, ADR 0004)
api/openapi.yaml          kontrakt
deploy/docker/            Dockerfile, compose
deploy/routeros/          setup.rsc, instrukcje kontenera
docs/                     SPEC, PLAN, ADR, przewodniki
test/e2e/                 testy end-to-end (fake RouterOS)
```

---

## 10. Testy

- Jednostkowe: segmentacja, numery, maszyna stanów, backoff, routing, auth (≥ 80% pokrycia w `internal/sms`, `internal/queue`).
- Integracyjne: **fake RouterOS** (`internal/connector/fake`, `httptest`) symulujący wysyłkę, skrzynkę, błędy, opóźnienia, 401.
- Wyścigi: `go test -race` w CI.
- E2E: uruchomiony binarny `tikker` + fake RouterOS + testy API i UI (Playwright, tylko jako narzędzie deweloperskie).
- Sprzętowe: checklista akceptacyjna na realnym urządzeniu w obu trybach wdrożenia (T51).

---

## 11. Open source i licencje

- Licencja projektu: **GNU GPL v3.0**. W każdym pliku źródłowym nagłówek SPDX
  `SPDX-License-Identifier: GPL-3.0-or-later` (decyzja właściciela, 2026-11-19).
- Zależności tylko na licencjach zgodnych z GPLv3 (MIT, BSD, ISC, 0BSD, Apache-2.0, MPL-2.0, LGPL).
  CI sprawdza je narzędziem `go-licenses` z listą dozwolonych licencji, a `reuse lint` sprawdza nagłówki.
- `THIRD_PARTY_NOTICES` generowany w release, do tego SBOM (SPDX) dołączany do wydań.
- Obrazy kontenera muszą umożliwiać dostęp do kodu źródłowego (GPL §6). Etykieta OCI
  `org.opencontainers.image.source` + tag wersji wskazuje dokładny commit.
- Wkład przez **DCO** (`Signed-off-by`), bez CLA. `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`.
- Znaki towarowe: „MikroTik” i „RouterOS” są znakami MikroTik. README zawiera zastrzeżenie o braku afiliacji.
- Kod generowany przez modele AI podlega tej samej licencji i przeglądowi. PR oznacza użyty model w opisie (przejrzystość).

---

## 12. Decyzje i pytania otwarte

Rozstrzygnięte (2026-11-19):
1. Licencja: **GPL-3.0-or-later**.
2. Gwarancja dostarczenia: **at-least-once**. Przy awarii w trakcie wysyłki lepszy jest duplikat niż utrata
   wiadomości. Wybór utrwala ADR 0002.
3. Strategia `split` przy konektorze bez sklejania (RouterOS): **osobne wiadomości tworzone przy zapisie**.
   API zapisuje N niezależnych wiadomości (każda z prefiksem `(i/N)`, wspólnym `client_ref` i tym samym rekordem
   idempotencji) i zwraca je wszystkie. Każda część ma własny cykl życia i ponowienia, więc awaria w połowie
   nie powoduje ponownej wysyłki już wysłanych części.

Otwarte:
4. Domyślny limit wysyłki per kanał, do ustalenia po pomiarach T00 (odłożonych).

