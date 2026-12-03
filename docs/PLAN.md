# tikker – plan realizacji MVP

Specyfikacja: [SPEC.md](SPEC.md). Architektura: [ADR 0001](adr/0001-architektura.md).

## 1. Modele i zasady pracy agentów

### 1.1 Przydział modeli

| Poziom | Główny (Claude) | Kiedy | Alternatywy |
|---|---|---|---|
| **L3** – krytyczne | Claude **Opus** | architektura, współbieżność, bezpieczeństwo, integracja z RouterOS, kontrakty | ChatGPT (model flagowy, np. GPT-5.x), Gemini Pro |
| **L2** – typowa implementacja | Claude **Sonnet** | moduły wg kontraktu, UI, testy integracyjne, wdrożenie | Gemini Pro, ChatGPT (flagowy), DeepSeek V4 Flash @ Hermes |
| **L1** – mechaniczne | Claude **Haiku** | scaffolding, konfiguracje CI, Dockerfile, dokumentacja, checklisty | DeepSeek V4 Flash @ Hermes, Gemini Flash, ChatGPT (mini) |

Konkretne wersje modeli alternatywnych należy dobrać do aktualnej oferty dostawców.
W tabeli zadań podana jest rodzina i poziom.

### 1.2 Reguły
1. **Przegląd krzyżowy:** PR napisany przez model jednego dostawcy przegląda model innego dostawcy
   (np. kod Sonnet → przegląd ChatGPT/Gemini; kod alternatywy → przegląd Claude Opus). Zadania L3 zawsze przegląda człowiek.
2. **Jeden PR = jedno zadanie.** W opisie PR podajemy ID zadania, użyty model i wynik przeglądu.
3. **Kontrakt przed kodem:** zadania implementacyjne opierają się na interfejsach z T04 i kontrakcie OpenAPI z T03. Zmiana kontraktu wymaga osobnego PR (L3).
4. **Definicja ukończenia (DoD):** obowiązkowe są wszystkie punkty:
   - `make lint test` przechodzi;
   - testy obejmują nowy kod;
   - nagłówki SPDX GPL-3.0 są obecne;
   - brak nowych zależności spoza listy dozwolonych licencji;
   - zaktualizowana dokumentacja;
   - `Signed-off-by` (DCO).
5. **Brak sprzętu nie blokuje pracy:** do czasu T00 implementacja opiera się na fake RouterOS (T13). Miejsca oznaczone w SPEC jako [WERYFIKACJA] mają być konfigurowalne lub odizolowane w konektorze.
6. Kontekst dla agenta to SPEC.md, PLAN.md (jego zadanie), ADR-y i `AGENTS.md` (powstaje w T01).

## 2. Fazy i zależności

```
Faza 0  T00 ───────────────────────────────┐ (sprzęt, równolegle do wszystkiego)
        T01 ─► T02                         │
        T03, T04 (równolegle z T01)        │
Faza 1  T10, T11, T13, T14  (po T01+T04)   │
        T12 (po T04,T13; finalizacja po T00)◄┘
        T15 (po T11,T12,T14) ─► T17
        T16 (po T11,T12)
Faza 2  T20 (po T11) ─► T21 (po T03,T15,T16,T20), T22 (po T11), T23
Faza 3  T30 (po T20) ─► T31, T32 ─► T33
Faza 4  T40 (po T02) ─► T41, T42, T43
Faza 5  T50 (po T21,T32) ; T51 (po T41,T42) ; T52
```

Maksymalna równoległość: Faza 0 (4 agentów), Faza 1 (4–5), Faza 3 i 4 równolegle.

## 3. Zadania

Format każdego zadania: **cel**, **wynik**, **kryteria akceptacji**, **zależności**, **model główny** i **alternatywa**.

### Faza 0 – Fundamenty

#### T00 – Weryfikacja zachowania RouterOS na sprzęcie
- **Cel:** potwierdzić wszystkie punkty [WERYFIKACJA] ze SPEC.
- **Wynik:** `docs/research/routeros-sms.md` z wynikami oraz zrzutami żądań i odpowiedzi
  (zanonimizowane: numery, IMEI, hasła), a także `scripts/probe/` (skrypt Go/curl do powtarzalnych pomiarów).
- **Zakres:**
  - minimalna wersja RouterOS;
  - minimalne polityki grupy;
  - format `/tool sms inbox`;
  - wysyłka długich SMS i UCS-2 (polskie znaki);
  - przepustowość wysyłki;
  - kody błędów (brak SIM, brak zasięgu, zły numer);
  - zachowanie przy pełnej skrzynce;
  - lista urządzeń LTE z obsługą `container` (arch., RAM, nośnik);
  - procedura `device-mode`.
- **Kryteria:** każdy punkt [WERYFIKACJA] ma odpowiedź „potwierdzone/obalone + dowód”. SPEC jest zaktualizowany.
- **Stan (2026-11-19):** część agentowa gotowa. Pomiary na sprzęcie **odłożone** decyzją właściciela. Do tego czasu kod opiera się na researchu, a założenia są oznaczone `ASSUMPTION(T00)` i [WERYFIKACJA].
- **Stan (2026-12-02):** pomiary na Chateau LTE12 (RouterOS 7.24.2, modem EG12-EA w trybie MBIM) wpisane do `docs/research/routeros-sms.md` (sekcja 5): W1–W5, W7–W13, W17 zmierzone, W6 częściowo. Nie wykonano: scenariuszy braku SIM, PIN-u i zasięgu (odłożone decyzją właściciela) ani testu kontenera (W14–W16). Do zrobienia osobno: naniesienie zmian na SPEC, zmiana klasyfikacji błędów konektora (L3, sekcja 2 pkt 6), poprawki `probe` (sekcja 5.10), golden files dla T12.
- **Zależności:** brak. **Wymaga człowieka z urządzeniem** (agent przygotowuje skrypty i checklistę, człowiek uruchamia).
- **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro (research dokumentacji).

#### T01 – Szkielet repozytorium
- **Wynik:**
  - `go.mod` (Go ≥ 1.23), struktura katalogów z SPEC §9 i `cmd/tikker` z `--version`;
  - `Makefile` (`build`, `test`, `lint`, `run`), `.golangci.yml`, `.editorconfig`;
  - nagłówki SPDX, `REUSE.toml`;
  - `CONTRIBUTING.md` (DCO), `CODE_OF_CONDUCT.md`, `SECURITY.md`;
  - `AGENTS.md` (zasady z §1.2 tego planu) i `CLAUDE.md` wskazujący na `AGENTS.md`;
  - README z zastrzeżeniem o znakach towarowych.
- **Kryteria:** `make build lint test` przechodzi lokalnie. `reuse lint` jest czysty.
- **Zależności:** brak. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T02 – CI (GitHub Actions)
- **Wynik:**
  - workflow: lint, `go test -race -cover`, build matrix (`amd64`, `arm64`, `arm/v7`);
  - kontrola licencji (`go-licenses check` z allowlistą z SPEC §11);
  - `reuse lint`, `govulncheck`;
  - dependabot dla Go i Actions.
- **Kryteria:** CI zielone na PR. Dodanie zależności GPL-niezgodnej (test) łamie build.
- **Zależności:** T01. **Model:** Claude Haiku. **Alternatywa:** ChatGPT (mini).

#### T03 – Kontrakt OpenAPI 3.1
- **Wynik:**
  - `api/openapi.yaml` wg SPEC §5: schematy, błędy RFC 9457, paginacja, `Idempotency-Key`, zakresy tokenów, przykłady;
  - lint (`vacuum` lub `redocly`, licencje OK) w CI.
- **Kryteria:** kontrakt przechodzi lint. Każdy endpoint ma przykłady i kody błędów. Przegląd człowieka.
- **Zależności:** brak. **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy).

#### T04 – Model domeny i interfejsy wewnętrzne
- **Wynik:**
  - `internal/domain` (encje, statusy, maszyna stanów z testami przejść, typy błędów `Transient`/`Permanent`/`Auth`);
  - interfejsy `Connector`, `Store` (repozytoria), `Clock`;
  - ADR 0002 (gwarancje dostarczenia, dzierżawy);
  - ADR 0003 (wybór bibliotek: router HTTP – stdlib `net/http`, `modernc.org/sqlite`, migracje `embed`, `nyaruka/phonenumbers`, htmx, Pico CSS).
- **Kryteria:** kompiluje się, maszyna stanów ma 100% pokrycia, ADR-y zatwierdzone przez człowieka.
- **Zależności:** brak (równolegle z T01, merge po T01). **Model:** Claude Opus. **Alternatywa:** Gemini Pro.

### Faza 1 – Rdzeń

#### T10 – Konfiguracja i logowanie
- **Wynik:**
  - `internal/config`: env `TIKKER_*` + YAML, walidacja, wartości domyślne z SPEC §8;
  - `log/slog` (JSON/text), maskowanie numerów (helper).
- **Kryteria:** testy tabelaryczne priorytetu env > YAML > domyślne. Błędna konfiguracja daje czytelny błąd i exit 2.
- **Zależności:** T01. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T11 – Warstwa danych (SQLite)
- **Wynik:**
  - `internal/store`: połączenie (WAL, `busy_timeout`, `synchronous` z konfiguracji);
  - migracje `embed` i implementacje repozytoriów z T04, z indeksami pod kolejkę (`status, next_attempt_at`) i dedup (`dedup_hash` UNIQUE);
  - atomowe „pobierz następną wiadomość z dzierżawą” (`UPDATE … RETURNING`);
  - zadanie retencji.
- **Kryteria:**
  - testy na bazie w pamięci i w pliku;
  - test współbieżnego pobierania (brak podwójnej dzierżawy) pod `-race`;
  - zero zapisów przy pustym odczycie.
- **Zależności:** T01, T04. **Model:** Claude Sonnet. **Alternatywa:** ChatGPT (flagowy).

#### T12 – Konektor `routeros-rest`
- **Wynik:**
  - `internal/connector/routeros`: klient REST (timeouty, keep-alive, TLS: CA / odcisk / insecure);
  - `Send`, `FetchInbox`, `DeleteInbox`, `Health`, wykrywanie portów LTE;
  - mapowanie błędów na `Transient`/`Permanent`/`Auth`;
  - limit jednego równoległego żądania wysyłki na port.
- **Kryteria:**
  - testy kontraktowe przeciw fake RouterOS (T13);
  - test przypięcia odcisku certyfikatu;
  - po T00: testy przeciw nagranym odpowiedziom z realnego sprzętu (golden files).
- **Zależności:** T04, T13. Finalizacja (golden files z realnego sprzętu) po pomiarach T00, które są odłożone. **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy).

#### T13 – Fake RouterOS
- **Wynik:**
  - `internal/connector/fake`: serwer `httptest` emulujący `/rest/tool/sms/*`, `/rest/interface/lte`, `/rest/system/resource`;
  - sterowanie scenariuszami: opóźnienia, 5xx, 401, pełna skrzynka, wstrzykiwanie SMS przychodzących, rejestr wysłanych;
  - binarka `cmd/fake-routeros` do testów E2E i lokalnego developmentu.
- **Kryteria:** API scenariuszy udokumentowane. Używany przez T12, T15, T16 i E2E.
- **Zależności:** T04. **Model:** Claude Sonnet. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T14 – Kodowanie, segmentacja, numery
- **Wynik:**
  - `internal/sms`: wykrywanie GSM-7 (tablica podstawowa + rozszerzenia) vs UCS-2;
  - liczenie segmentów (160/153, 70/67), transliteracja PL→ASCII;
  - strategie `reject|split|truncate`, normalizacja E.164 (`nyaruka/phonenumbers`).
- **Kryteria:** testy tabelaryczne z przypadkami brzegowymi (znaki rozszerzone `€[]{}`, emoji – pary surogatów, dokładnie 160/161 znaków, polskie znaki); fuzz test segmentacji.
- **Zależności:** T01. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T15 – Kolejka i dispatcher
- **Wynik:**
  - `internal/queue`: worker per kanał, token bucket, pobieranie z dzierżawą;
  - backoff z jitterem, `max_attempts`, `expires_at`;
  - odzyskiwanie wygasłych dzierżaw po restarcie;
  - łagodne zamknięcie, wybudzanie workera po nowej wiadomości (bez busy-pollingu bazy).
- **Kryteria:**
  - testy z fałszywym zegarem;
  - test „kill w trakcie wysyłki” zgodny z ADR 0002;
  - brak wycieków goroutine (`goleak`, MIT);
  - limit szybkości jest dotrzymany.
- **Zależności:** T11, T12, T14. **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy).

#### T16 – Poller skrzynki odbiorczej
- **Wynik:**
  - `internal/inbox`: cykl pobierz → zapisz (dedup) → usuń z routera;
  - sklejanie wieloczęściowych (wg T00), backoff przy błędach kanału.
- **Kryteria:**
  - test „awaria między zapisem a usunięciem” nie daje duplikatów w bazie;
  - test pełnej skrzynki;
  - zero zapisów do bazy przy pustej skrzynce.
- **Zależności:** T11, T12. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T17 – Routing i health-check kanałów
- **Wynik:**
  - wybór kanału wg SPEC §4.4;
  - `internal/health`: okresowe `Health`, przejścia `ok/degraded/down`, zapis sygnału i operatora;
  - histereza (bez „migotania” stanu).
- **Kryteria:** testy wyboru kanału (tagi, remisy, brak zdrowych) i przejść stanów.
- **Zależności:** T15. **Model:** Claude Sonnet. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

### Faza 2 – API i bezpieczeństwo

#### T20 – Uwierzytelnianie i autoryzacja
- **Wynik:**
  - `internal/auth`: użytkownicy (argon2id), sesje (cookie, rotacja ID po logowaniu);
  - CSRF, limit prób logowania;
  - tokeny API (`tkr_<prefix>_<secret>`, hash, zakresy, wygasanie, `last_used_at`);
  - middleware ról i zakresów, bootstrap admina, dziennik audytu.
- **Kryteria:** testy negatywne (zły token, wygasły, brak zakresu, CSRF, brute-force). Porównania w stałym czasie. Przegląd człowieka.
- **Zależności:** T11. **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy).

#### T21 – Implementacja REST API
- **Wynik:**
  - `internal/api`: handlery wg `api/openapi.yaml` na stdlib `net/http`;
  - walidacja, problem+json, paginacja kursorowa;
  - `Idempotency-Key`, batch, limit żądań per token.
- **Kryteria:** test zgodności odpowiedzi z kontraktem (walidator OpenAPI w testach) i testy E2E z fake RouterOS: wyślij → `sent`, odbierz → widoczne w `GET /messages`.
- **Zależności:** T03, T15, T16, T20. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T22 – Szyfrowanie sekretów
- **Wynik:** `internal/secrets`: AES-256-GCM, klucz z env lub generowany plik 0600, integracja z repozytorium urządzeń (hasło tylko do zapisu w API/UI).
- **Kryteria:** testy round-trip i manipulacji szyfrogramem. Hasło nigdy nie pojawia się w logach ani odpowiedziach.
- **Zależności:** T11. **Model:** Claude Sonnet (przegląd: Opus). **Alternatywa:** ChatGPT (flagowy).

#### T23 – Health/ready i diagnostyka
- **Wynik:**
  - `/healthz` (proces żyje) i `/readyz` (baza, klucz sekretów, dispatcher; stan kanałów nie wpływa na gotowość – zgodnie z `api/openapi.yaml`);
  - `--check-config`;
  - `HEALTHCHECK` w obrazie (T40) przez sam `tikker healthcheck`.
- **Zależności:** T11, T17. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

### Faza 3 – Panel WWW

#### T30 – Fundament UI
- **Wynik:**
  - `internal/web`: layout (`html/template`), htmx i Pico CSS osadzone (`go:embed`, z plikami licencji);
  - i18n PL/EN, CSP bez `unsafe-inline`;
  - strony logowania i kreatora pierwszego admina, nawigacja wg roli.
- **Kryteria:** działa bez zewnętrznych CDN. Test CSP. Dostępność: etykiety formularzy, kontrast.
- **Zależności:** T20. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T31 – UI: pulpit, wysyłka, wiadomości
- **Wynik:**
  - pulpit (kanały ze stanem i sygnałem, długość kolejki, ostatnie błędy; odświeżanie htmx);
  - formularz wysyłki z licznikiem znaków i segmentów na żywo (endpoint podglądu korzystający z `internal/sms`);
  - lista wiadomości z filtrami i szczegóły z anulowaniem.
- **Zależności:** T30, T21. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T32 – UI: urządzenia, tokeny, użytkownicy, audyt
- **Wynik:**
  - urządzenia (dodaj, test połączenia z wykryciem portów, edycja kanałów: tagi, limity, transliteracja);
  - tokeny z jednorazowym podglądem sekretu;
  - użytkownicy i role;
  - podgląd dziennika audytu.
- **Zależności:** T30, T22. **Model:** Claude Sonnet. **Alternatywa:** ChatGPT (flagowy).

#### T33 – Testy E2E UI
- **Wynik:** `test/e2e`: Playwright (narzędzie dev, Apache-2.0) przeciw `tikker` + `fake-routeros`. Scenariusze: pierwsze uruchomienie, dodanie urządzenia, wysyłka, odbiór, token, role.
- **Kryteria:** uruchamiane w CI, stabilne (bez `sleep`, oczekiwanie na stan).
- **Zależności:** T31, T32. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.
- **Stan (2026-11-23):** zrobione przez Claude Code (Sonnet) na `task/t33-e2e-ui`. 11 testów w 7 scenariuszach, zielone lokalnie (`make e2e`, `npx playwright test`). Izolacja per test: fixture startuje własny tikker + fake-routeros z osobnym SQLite na wolnych portach, bez `sleep`. Job `e2e` dodany do `.github/workflows/ci.yml` + target `make e2e`. Do przeglądu krzyżowego przez inny model.

### Faza 4 – Pakowanie i wdrożenie

#### T40 – Obraz kontenera
- **Wynik:**
  - `deploy/docker/Dockerfile`: multi-stage, `CGO_ENABLED=0`, `FROM scratch` + certyfikaty CA + tzdata;
  - użytkownik nie-root, `VOLUME /data`, etykiety OCI (`source`, `revision`, `licenses=GPL-3.0`);
  - `docker buildx` dla `amd64`, `arm64`, `arm/v7`.
- **Kryteria:** obraz ≤ 25 MB. Uruchamia się z rootfs read-only. Pomiar RSS w spoczynku ≤ 40 MB.
- **Zależności:** T02 (finalnie po T21). **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T41 – Wdrożenie na MikroTiku (kontener)
- **Wynik:**
  - `deploy/routeros/setup.rsc` (parametryzowany): grupa i użytkownik z minimalnymi politykami, `/tool sms`;
  - usługa `www-ssl` z certyfikatem i `address=` ograniczonym do podsieci veth;
  - `veth`, bridge, NAT/firewall dla panelu, `/container/mounts`, `envs`, pull obrazu;
  - `docs/deploy-mikrotik.md`: wymagania (arch., RAM, nośnik), `device-mode`, aktualizacja obrazu, kopia `/data`.
- **Kryteria:** procedura przetestowana na urządzeniu z T00 (przez człowieka). Skrypt jest idempotentny.
- **Zależności:** T40, T00. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T42 – Wdrożenie serwerowe
- **Wynik:**
  - `deploy/docker/compose.yaml` (tikker + opcjonalnie Caddy jako reverse proxy TLS);
  - unit systemd dla binarki;
  - `docs/deploy-server.md` z sekcją WireGuard do routerów za CGNAT i konfiguracją routera (`setup.rsc` w trybie „bez kontenera”).
- **Zależności:** T40. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T43 – Pipeline wydań
- **Wynik:**
  - GoReleaser (MIT): binarki, obrazy GHCR multi-arch, checksumy;
  - SBOM (SPDX), podpis cosign, `THIRD_PARTY_NOTICES`;
  - changelog z Conventional Commits, archiwum źródeł przy wydaniu (GPL §6).
- **Kryteria:** wydanie testowe `v0.1.0-rc1` z tagu przechodzi end-to-end.
- **Zależności:** T40, T02. **Model:** Claude Sonnet. **Alternatywa:** ChatGPT (flagowy).

### Faza 5 – Jakość i wydanie

#### T50 – Model zagrożeń i przegląd bezpieczeństwa
- **Wynik:**
  - `docs/security/threat-model.md` (STRIDE: API, UI, sekrety, kanał do routera, kontener na routerze);
  - przegląd kodu `auth`, `secrets`, `api`, `web`, `connector`;
  - lista poprawek jako issues.
- **Kryteria:** brak otwartych problemów o wadze wysokiej przed `v0.1.0`.
- **Zależności:** T21, T32. **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy). Zalecane uruchomienie obu dla niezależności.
- **Stan (2026-11-23):** model zagrożeń (Opus) i przegląd kodu gotowe w `docs/security/threat-model.md` + `docs/security/review-T50.md`. Przegląd krzyżowy (Codex) potwierdził większość findings i podniósł **F-01 (kreator `/setup` bez sekretu) do high** → kryterium „brak wysokich przed v0.1.0” **NIE jest spełnione**, naprawa to osobny issue (#1, P1). Pozostałe R2–R8 medium. F-05 do pomiaru w T51.

#### T51 – Testy akceptacyjne na sprzęcie
- **Wynik:** `docs/testing/hardware-checklist.md` oraz raport z przebiegu w obu trybach.
  - Wysyłka: PL znaki, długi SMS.
  - Odbiór, w tym wieloczęściowy.
  - Restart routera i kontenera w trakcie kolejki.
  - Utrata zasięgu, wyjęcie SIM.
  - Zmiana hasła na routerze, czyli stan `Auth`.
  - 24 h pracy z pomiarem RAM i zapisów na nośnik.
- **Zależności:** T41, T42. **Wymaga człowieka.** **Model:** Claude Haiku (checklista, raport). **Alternatywa:** Gemini Flash.

#### T52 – Dokumentacja użytkownika
- **Wynik:** README (szybki start dla obu trybów), `docs/user-guide.md` (PL + EN), przykłady API (curl, Python, PHP), FAQ (CGNAT, UCS-2, limity).
- **Stan (2026-11-24):** zrobione. README: zaktualizowany status, odnośniki do przewodnika, webhooków, metryk, agenta i modelu zagrożeń, szybki start dla trybu kontenera i serwerowego. `docs/user-guide.md` i `docs/user-guide.en.md` (ta sama treść) obejmują pierwsze uruchomienie (`TIKKER_ADMIN_PASSWORD` lub kreator `/setup` z `TIKKER_SETUP_SECRET`), panel, urządzenia i kanały, wysyłkę (GSM-7/UCS-2, segmenty, transliterację), skrzynkę, tokeny i zakresy, role, audyt, kopie `/data` oraz FAQ. Przykłady API (curl, Python stdlib, PHP curl) zweryfikowano na działającej instancji z `fake-routeros`: wysyłka z `Idempotency-Key` (w tym powtórzenie i `422` przy innym ciele), status, lista przychodzących, limity segmentów, transliteracja i `unsupported_characters`. Wartości domyślne i kody błędów sprawdzono w kodzie. Do przeglądu krzyżowego. Nieweryfikowane na sprzęcie RouterOS: ograniczenia kanału `routeros-rest` (1 segment, tylko GSM-7) to `ASSUMPTION(T00)`.
- **Zależności:** T21, T41, T42. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

## 4. Podsumowanie przydziału

| ID | Zadanie | Główny | Alternatywa |
|---|---|---|---|
| T00 | Weryfikacja RouterOS (+człowiek) | Sonnet | Gemini Pro |
| T01 | Szkielet repo | Haiku | DeepSeek V4 Flash @ Hermes |
| T02 | CI | Haiku | ChatGPT (mini) |
| T03 | OpenAPI | Opus | ChatGPT (flagowy) |
| T04 | Domena, interfejsy, ADR | Opus | Gemini Pro |
| T10 | Konfiguracja, logi | Haiku | DeepSeek V4 Flash @ Hermes |
| T11 | SQLite store | Sonnet | ChatGPT (flagowy) |
| T12 | Konektor RouterOS REST | Opus | ChatGPT (flagowy) |
| T13 | Fake RouterOS | Sonnet | DeepSeek V4 Flash @ Hermes |
| T14 | Kodowanie, segmentacja, numery | Sonnet | Gemini Pro |
| T15 | Kolejka i dispatcher | Opus | ChatGPT (flagowy) |
| T16 | Poller skrzynki | Sonnet | Gemini Pro |
| T17 | Routing, health | Sonnet | DeepSeek V4 Flash @ Hermes |
| T20 | Auth | Opus | ChatGPT (flagowy) |
| T21 | REST API | Sonnet | Gemini Pro |
| T22 | Szyfrowanie sekretów | Sonnet (+Opus review) | ChatGPT (flagowy) |
| T23 | Health/ready | Haiku | DeepSeek V4 Flash @ Hermes |
| T30 | Fundament UI | Sonnet | Gemini Pro |
| T31 | UI: pulpit, wysyłka, wiadomości | Sonnet | Gemini Pro |
| T32 | UI: urządzenia, tokeny, użytkownicy | Sonnet | ChatGPT (flagowy) |
| T33 | E2E UI | Haiku | DeepSeek V4 Flash @ Hermes |
| T40 | Obraz kontenera | Haiku | DeepSeek V4 Flash @ Hermes |
| T41 | Wdrożenie na MikroTiku (+człowiek) | Sonnet | Gemini Pro |
| T42 | Wdrożenie serwerowe | Haiku | DeepSeek V4 Flash @ Hermes |
| T43 | Pipeline wydań | Sonnet | ChatGPT (flagowy) |
| T50 | Bezpieczeństwo | Opus | ChatGPT (flagowy) |
| T51 | Testy sprzętowe (+człowiek) | Haiku | Gemini Flash |
| T52 | Dokumentacja | Haiku | DeepSeek V4 Flash @ Hermes |

Rozkład: Opus 6, Sonnet 13, Haiku 9. Przeglądy krzyżowe są dodatkowe (§1.2).

## 5. Po MVP (backlog, kolejność proponowana)
1. Konektor `agent` (skrypt RouterOS pull przez HTTPS, działa za CGNAT bez VPN) – Opus / ChatGPT (flagowy). **Stan (2026-11-24):** zaimplementowane (PR #11). Przegląd wykazał błędy (niedziałający `agent.rsc`, możliwa utrata SMS przychodzących, duplikaty bez flagi, nieużywana konfiguracja); poprawione w PR #13, a domyślne `agent.ucs2: false` i `agent.max_segments: 1` w PR #14. Skrypt RouterOS nadal niezweryfikowany na sprzęcie (T00/T51); obsługuje tylko jednosegmentowe GSM-7. Otwarte: komenda wydana wielokrotnie i przyjęta przy ostatniej próbie kończy jako `failed` (wymaga zmiany kontraktu konektora).
2. Webhooki (przychodzące SMS, zmiany statusu; podpis HMAC, ponowienia) – Sonnet / Gemini Pro. **Zrobione (2026-11-23):** `POST` na `incoming_sms` i `message_status`, HMAC-SHA256 + signed delivery id, trwała kolejka SQLite z retry, API `/api/v1/webhooks`, SSRF-guard; `docs/webhooks.md`.
3. Metryki Prometheus – Haiku / DeepSeek V4 Flash @ Hermes. **Zrobione (2026-11-23):** `GET /metrics` (text exposition, bez zewnętrznej zależności), metryki kolejki + zdrowia kanałów + startu; `docs/metrics.md`.
4. PostgreSQL jako alternatywny store – Sonnet / ChatGPT (flagowy).
5. Bramka e-mail↔SMS, CLI – Sonnet / Gemini Pro. **Zrobione (2026-11-24):** CLI `tikker sms send|get|list|cancel|inbox` (PR #15, `internal/client`, sekcja 11 przewodnika) oraz bramka e-mail↔SMS (PR #17, ADR 0004): serwer SMTP submission `internal/mailgw` (AUTH tokenem API z `sms:send`, TLS poza loopbackiem, bez przekazywania, `Message-ID` jako klucz idempotencji, limity sesji i połączeń) oraz powiadomienia e-mail o SMS-ach przychodzących `internal/mailnotify` (trwała kolejka `mail_outbox`, ponowienia do `max_age`, limit na godzinę). Obie funkcje domyślnie wyłączone; `docs/email-gateway.md`, model zagrożeń §3a.
6. Raporty doręczenia (jeśli RouterOS/modem udostępni) – Opus / ChatGPT (flagowy).
7. Warstwy zgodności API: Twilio, SMSEagle (v1 i v2), rozszerzenia SMTP→SMS. **Stan (2026-12-02):** zaplanowane, szczegóły w §7.

## 6. Modemy USB z `ppp-client` (T60–T67)

**Cel:** kanał na modemie USB (np. Huawei E3372 w trybie „stick”) podłączonym do routera bez interfejsu `lte`
(np. hEX). RouterOS widzi taki modem jako port szeregowy (`/port`, np. `usb2`) z kilkoma kanałami (tty),
a połączenie danych jako `/interface ppp-client`. SMS idą przez `/tool sms` z `port=usb2` i numerem kanału
innym niż kanał danych PPP. Decyzja: [ADR 0005](adr/0005-modemy-szeregowe.md).

**Stan (2026-12-02):** T60–T67 zrobione na gałęzi `claude/focused-pascal-sbedbo` (do przeglądu człowieka: ADR 0005,
kontrakt T61, konektor T63). Test E2E na fake RouterOS (`-serial usb2:3:0:1`): test urządzenia wykrywa port szeregowy
z sugerowanym kanałem, kanał `usb2`/2 jest `ok`, SMS idzie z `channel=2`, kanał danych PPP i `modem_channel` na porcie
LTE dają `down` z czytelnym powodem. Otwarte: T68 (sprzęt); opcja konektora `SerialInfo` nie ma jeszcze zmiennej
konfiguracyjnej (konfiguracja nie ma wzorca opcji `routeros-rest`), więc `ppp-client info` jest wyłączone.

Poza zakresem: modemy HiLink (widoczne jako ethernet, RouterOS nie obsługuje w nich SMS) i konektor `agent`
(odrzuca kanał szeregowy błędem `Permanent`; obsługa w osobnym zadaniu po T00).

### Zależności

```
T60 ─► T61 ─┬─► T62 ─► T63 ─┐
            ├─► T64 ───────►├─► T66
            └─► T65         │
T60 ─► T67 (szkic) ─────────┴─► T67 (finalizacja) ; T68 (sprzęt, człowiek)
```

#### T60 – ADR i specyfikacja portów szeregowych
- **Wynik:** ADR 0005, poprawki SPEC §3 i §4.1, punkty [WERYFIKACJA] dla modemów szeregowych.
- **Kryteria:** decyzje: rodzaj portu wykrywa konektor; numer kanału modemu w kanale tikkera; zachowanie
  `Health` bez danych o rejestracji; konflikt z kanałem danych PPP.
- **Zależności:** brak. **Poziom:** L3. **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy).

#### T61 – Kontrakt: `modem_channel` i porty szeregowe
- **Wynik:** `api/openapi.yaml` (`Channel.modem_channel`, `ChannelCreate/Update.modem_channel`,
  `DeviceTestResult.serial_ports`, schemat `SerialPort`), `domain.Channel.ModemChannel`,
  `connector.ChannelRef.ModemChannel`, `connector.PortInfo.Kind/Serial`, `connector.ChannelHealth.RegistrationUnknown`.
- **Kryteria:** zmiany wyłącznie addytywne; `make lint test` przechodzi bez zmian w zachowaniu.
- **Zależności:** T60. **Poziom:** L3 (kontrakt, osobny PR, przegląd człowieka). **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy).

#### T62 – Fake RouterOS: porty szeregowe i `ppp-client`
- **Wynik:** w `internal/connector/fake`: `GET /rest/port`, `GET /rest/interface/ppp-client`,
  `POST /rest/interface/ppp-client/info`, obsługa argumentu `channel` w `/tool/sms/send` (rejestr wysłanych
  zapisuje kanał; wysyłka na kanale danych aktywnego `ppp-client` daje błąd jak RouterOS [WERYFIKACJA]),
  sterowanie scenariuszami (dodanie modemu szeregowego, liczba kanałów, `ppp-client` running/disabled, błąd `info`).
- **Kryteria:** testy fake'a; README fake'a zaktualizowane; istniejące testy bez zmian.
- **Zależności:** T61. **Poziom:** L2. **Model:** Claude Sonnet. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T63 – Konektor `routeros-rest`: porty szeregowe
- **Wynik:** `Probe` wykrywa porty z `/port` (z `channels`, `used-by`, powiązanym `ppp-client`, kanałem danych i info);
  `Health` dla portu szeregowego (istnienie portu, stan `ppp-client`, opcjonalnie `info` za opcją konektora);
  `Send` przekazuje `channel` przy `ModemChannel != nil`; `Health` zwraca błąd `Permanent`, gdy kanał SMS jest kanałem
  danych włączonego `ppp-client` albo gdy `ModemChannel` ustawiono dla portu LTE; `FetchInbox` porównuje port i kanał
  z `/tool sms`. Założenia oznaczone `ASSUMPTION(T00)`.
- **Kryteria:** testy kontraktowe przeciw fake (T62) dla wszystkich ścieżek; README konektora zaktualizowane;
  brak regresji dla portów LTE.
- **Zależności:** T61, T62. **Poziom:** L3 (integracja z RouterOS). **Model:** Claude Opus. **Alternatywa:** ChatGPT (flagowy).

#### T64 – Store i REST API: `modem_channel`, `serial_ports`
- **Wynik:** migracja `0008_modem_channel.sql`, repozytorium kanałów, `internal/admin` (tworzenie/zmiana kanału,
  wynik testu urządzenia z portami szeregowymi), `internal/api` (DTO, walidacja 0–15, `PATCH` z `null`).
- **Kryteria:** testy migracji, repozytorium i API (zakres 0–15, `null` w `PATCH` czyści wartość). API nie sprawdza
  rodzaju portu: zna go dopiero konektor, a błędną konfigurację zgłasza `Health` (ADR 0005).
- **Zależności:** T61. **Poziom:** L2. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T65 – Przekazanie kanału modemu i klasyfikacja zdrowia
- **Wynik:** `ModemChannel` w każdym `connector.ChannelRef` (`queue`, `health`, `inbox`); `health.classify`:
  `Running && RegistrationUnknown` → `ok` (bez operatora i sygnału).; konektor `agent` odrzuca `ModemChannel != nil`
  błędem `Permanent` (ADR 0005 pkt 7).
- **Kryteria:** testy tabelaryczne `classify`; test, że worker, poller i health checker przekazują kanał modemu.
- **Zależności:** T61. **Poziom:** L1. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T66 – Panel WWW: porty szeregowe
- **Wynik:** strona testu urządzenia pokazuje porty szeregowe (kanały, `used-by`, `ppp-client`, sugerowany kanał SMS);
  formularz kanału z polem „kanał modemu”; tłumaczenia pl/en.
- **Kryteria:** testy stron; ostrzeżenie w UI, gdy wybrany kanał jest kanałem danych `ppp-client`.
- **Zależności:** T63, T64. **Poziom:** L2. **Model:** Claude Sonnet. **Alternatywa:** Gemini Pro.

#### T67 – Dokumentacja modemów USB
- **Wynik:** sekcja w `docs/user-guide.md` i `docs/user-guide.en.md` (konfiguracja RouterOS: `/port`, `ppp-client`
  `data-channel`/`info-channel`, `/tool sms set port=usbN channel=M`), uzupełnienie `docs/deploy-mikrotik.md`,
  punkty do `docs/research/t00-checklist.md`, aktualizacja stanu w PLAN.
- **Kryteria:** komendy spójne z ADR 0005; [WERYFIKACJA] przy niepotwierdzonych założeniach.
- **Zależności:** T60 (szkic), T63/T66 (finalizacja). **Poziom:** L1. **Model:** Claude Haiku. **Alternatywa:** DeepSeek V4 Flash @ Hermes.

#### T68 – Weryfikacja na sprzęcie
- **Wynik:** wyniki punktów T00-USB z checklisty (hEX + modem Huawei w trybie szeregowym), golden files dla konektora.
- **Zależności:** T63. **Wymaga człowieka z urządzeniem.** **Model:** Claude Haiku (checklista, zapis wyników). **Alternatywa:** Gemini Flash.

| Zadanie | Opis | Poziom | Model główny | Alternatywa |
|---|---|---|---|---|
| T60 | ADR i SPEC | L3 | Opus | ChatGPT (flagowy) |
| T61 | Kontrakt | L3 | Opus | ChatGPT (flagowy) |
| T62 | Fake RouterOS | L2 | Sonnet | DeepSeek V4 Flash @ Hermes |
| T63 | Konektor | L3 | Opus | ChatGPT (flagowy) |
| T64 | Store i API | L2 | Sonnet | Gemini Pro |
| T65 | Przekazanie kanału, zdrowie | L1 | Haiku | DeepSeek V4 Flash @ Hermes |
| T66 | Panel WWW | L2 | Sonnet | Gemini Pro |
| T67 | Dokumentacja | L1 | Haiku | DeepSeek V4 Flash @ Hermes |
| T68 | Sprzęt (+człowiek) | L1 | Haiku | Gemini Flash |

## 7. Warstwy zgodności API (Twilio, SMSEagle, SMTP→SMS)

Cel: istniejące integracje pisane pod Twilio albo SMSEagle (SDK, Zabbix, Nagios, PRTG, Home Assistant) wysyłają
i odbierają SMS-y przez tikkera po zmianie samego adresu i danych logowania. Każda warstwa to cienki adapter protokołu
nad `sending.Service` (ta sama walidacja, kolejka, kanały, limity, audyt z `source=twilio|smseagle`). Wszystkie warstwy
są domyślnie wyłączone. `api/openapi.yaml` pozostaje bez zmian poza polem `format` webhooków (C04). Kontrakty zgodności
trafiają do `api/compat/`. SMTP→SMS już istnieje (ADR 0004, `internal/mailgw`), więc tu planujemy tylko rozszerzenia.

### 7.1 Decyzje właściciela (2026-12-02), wejście do ADR 0006

1. **Account SID w Twilio:** deterministyczny `AC` + 32 znaki hex, liczony z ID tokenu i pokazywany w panelu.
   Hasło w HTTP Basic to token API `tkr_…` (zakres `sms:send`/`sms:read`). SID w ścieżce musi pasować do tokenu.
   Message SID = `SM` + ULID wiadomości w hex (odwracalne, bez tabeli).
2. **Podpis `X-Twilio-Signature`:** osobny sekret podpisu (zaszyfrowany przez `internal/secrets`), bo tikker
   przechowuje tylko hash tokenu. Użytkownik wpisuje ten sekret w walidatorze po swojej stronie.
3. **Ścieżki:** każda warstwa ma prefiks `/compat/twilio/2010-04-01/…` i `/compat/smseagle/{api/v2,http_api,jsonrpc}/…`,
   a dodatkowo aliasy w korzeniu (`/2010-04-01/`, `/api/v2/`, `/http_api/`, `/jsonrpc/`) dla klientów, w których
   zmienia się tylko host. Aliasy można wyłączyć (`compat.<api>.root_paths`; wartość domyślną ustala ADR).
4. **SMSEagle:** zarówno API v1 (`/http_api/*`, `/jsonrpc/sms`), jak i v2 (`/api/v2/messages/*`). Dane logowania
   v1 w query string wymagają redakcji w logach i flagi `allow_query_credentials`.
5. **Poza zakresem:** MMS, Messaging Services, status `delivered` (zależy od raportów doręczenia, §5 #6),
   konta podrzędne, auto-odpowiedzi TwiML.

### 7.2 Zadania

| ID | Zadanie | Model | Zależy od | Wynik |
|---|---|---|---|---|
| C00 | Research specyfikacji Twilio Messages API (pola, kody błędów, daty RFC 2822, stronicowanie, `StatusCallback`, podpis, webhook przychodzący) oraz SMSEagle v1/v2 | Sonnet | – | `docs/research/compat-apis.md`, fikstury `testdata/compat/`; niepewne punkty jako [WERYFIKACJA]. **Stan (2026-12-02):** zrobione (Gemini Pro): raport w `docs/research/compat-apis.md` + 25 fikstur w `testdata/compat/{twilio,smseagle}/` (zweryfikowane wektory HMAC-SHA1). **Poprawki (2026-12-02):** przegląd krzyżowy Codex — skorygowano ustalenia wg źródeł (SMSEagle: rozdzielono `text`/`xml` HTTP v1 od `simple`/`extended` JSON-RPC, oznaczono fikstury odpowiedzi v2 jako SYNTHETIC/`[WERYFIKACJA]`, poprawiono `modemno`/retry 24 h, `YYYYmmDDHHMM`, pełny rekord `sentitems` i źródła `/apiv1/`; Twilio: potwierdzono ścieżki `.json` w SDK, `price_unit` nullable i `partially_delivered`, klucze `DateSent<`/`DateSent>`, opcjonalne `code`/`more_info` oraz ostrzeżenie `20001`, sortowanie/deduplikację w podpisie oraz parametry/retry webhooków). Otwarte 21 punktów `[WERYFIKACJA]` (`W-TW-02..09`, `W-SE-01..09`, `W-SE-11..14`) do potwierdzenia na OpenAPI/SDK przed C01/C13/C23 |
| C01 | ADR 0006 i kontrakty `api/compat/twilio.yaml`, `api/compat/smseagle-v2.yaml` | Opus + człowiek | C00 | decyzje z §7.1, mapowanie statusów i błędów |
| C02 | Szkielet `internal/compat`: konfiguracja `compat.*` i walidacja, montowanie prefiksów i aliasów przed panelem, adaptery auth (Basic, nagłówek, query), audyt, wspólny limit na token, metryka `tikker_compat_requests_total` | Sonnet | C01 | handlery `501` w docelowych ścieżkach |
| C03 | Store: numeryczne ID wiadomości dla SMSEagle, tabela `compat_callbacks` z dzierżawami (wzorzec `mail_outbox`) | Opus | C01 | migracja, testy `storetest` |
| C04 | Kontrakt: pole `format` (`tikker`/`twilio`/`smseagle`) w `/webhooks` | Opus + człowiek | C01 | osobny PR L3 |
| C10 | Twilio: `POST/GET …/Messages.json`, `GET/DELETE …/Messages/{Sid}.json` (DELETE = anulowanie w kolejce), filtry i stronicowanie, błędy w formacie Twilio, `From` → kanał | Sonnet | C02 | `internal/compat/twilio` |
| C11 | Twilio `StatusCallback`: at-least-once z dzierżawą i backoffem, ochrona SSRF jak w webhookach, HMAC-SHA1 | Opus | C03, C10 | testy z wektorami Twilio |
| C12 | SMS przychodzące w formacie Twilio (webhook `format: twilio`, podpis) | Sonnet | C04, C10 | `internal/webhook` |
| C13 | Testy z SDK twilio-python i twilio-node (`make compat-test`, opcjonalny job CI; SDK poza `go.mod`) | Haiku | C10, C11 | skrypty, przykłady |
| C20 | SMSEagle v2: wysyłka, status, skrzynka odbiorcza, nagłówek `access-token`, `modem_no` → kanał | Sonnet | C02, C03 | `internal/compat/smseagle` |
| C21 | SMSEagle v1: `/http_api/*` (GET/POST, `responsetype` text/xml/json), `/jsonrpc/sms`, redakcja danych logowania z query | Sonnet, przegląd Opus | C20 | handlery v1 |
| C22 | SMS przychodzące w formacie SMSEagle (webhook `format: smseagle`) | Sonnet | C04, C20 | `internal/webhook` |
| C23 | Testy z integracjami Zabbix, Nagios i PRTG pisanymi pod SMSEagle | Haiku | C21 | skrypty, przykłady |
| C30 | Analiza luk `mailgw` względem konwencji e-mail→SMS (`numer+tag@domena`, odbiorca w temacie, wiele domen, `modem_no`) | Sonnet | C00 | rekomendacja; zakres wybiera właściciel |
| C31 | Implementacja wybranych rozszerzeń SMTP→SMS i aktualizacja `docs/email-gateway.md` | Sonnet, przegląd Opus | C30 | kod, testy |
| C40 | Panel: dane Twilio (SID, URL, sekret podpisu) i SMSEagle (URL-e v1/v2) przy tokenie | Sonnet | C10, C20 | `internal/web` |
| C41 | Dokumentacja `docs/compat-twilio.md`, `docs/compat-smseagle.md`, przewodnik PL i EN | Haiku | C13, C23 | dokumenty |
| C42 | Model zagrożeń §3b i przegląd bezpieczeństwa całej warstwy | Opus + przegląd krzyżowy + człowiek | wszystkie | `docs/security/threat-model.md`, findings |

```
C00 ─► C01 ─┬─► C02 ─┬─► C10 ─► C11 ─► C13 ─┐
            │        │     └──► C12 (po C04) │
            ├─► C03 ─┤                       ├─► C40, C41 ─► C42
            ├─► C04  └─► C20 ─► C21 ─► C23 ──┘
            │              └──► C22 (po C04)
C00 ─► C30 ─► C31
```

Rozkład: Opus 5 (C01, C03, C04, C11, C42) oraz przeglądy C21 i C31, Sonnet 10, Haiku 3. Po C02 i C03 równolegle
mogą pracować do 4 agentów, każdy w osobnym worktree. Jeden PR = jedno zadanie (§1.2).
