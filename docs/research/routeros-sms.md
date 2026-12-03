# RouterOS i SMS: weryfikacja założeń SPEC (T00)

Dokument zbiera wszystkie punkty oznaczone **[WERYFIKACJA]** w [SPEC](../SPEC.md) oraz zakres T00 z [PLAN](../PLAN.md).
Kolumnę „Wynik pomiaru” uzupełniono 2026-12-02 pomiarami na Chateau LTE12 z RouterOS 7.24.2 (szczegóły w sekcji 5),
według [t00-checklist.md](t00-checklist.md) i narzędziem [`scripts/probe`](../../scripts/probe/README.md).

- Research wykonano 2026-11-19 na publicznej dokumentacji i forum MikroTik (sieć działała). Strony pobierano
  narzędziem, które streszcza treść, więc cytaty i liczby warto przy ostatecznej decyzji sprawdzić w źródle.
- Statusy:
  - **dokumentacja**: twierdzenie wynika z oficjalnej dokumentacji MikroTik (podano wersję strony, jeśli znana);
  - **forum**: zgłoszenie użytkownika lub pracownika wsparcia, bez gwarancji dla bieżącej wersji;
  - **do pomiaru**: nie znaleziono wiarygodnego źródła, trzeba zmierzyć na sprzęcie;
  - **niezweryfikowane**: wiedza własna autora, bez źródła w tej sesji.
- Dokumentacja MikroTik nie podaje wersji RouterOS przy większości opisów SMS. Wiele stron SMS wygląda na
  nieaktualne (np. „UCS2 not supported”), dlatego nawet punkty „dokumentacja” dotyczące kodowania wymagają pomiaru
  na docelowej wersji.

## 1. Tabela punktów [WERYFIKACJA]

| ID | Punkt (źródło) | Wynik researchu | Status | Wynik pomiaru |
|---|---|---|---|---|
| W1 | Minimalna wersja RouterOS z poprawnym `/rest/tool/sms/*` (SPEC §3.1) | REST API istnieje od v7.1beta4 [D1]. Usługa `www` (HTTP) działa dopiero od v7.9 [D1], `www-ssl` wcześniej. `/rest/tool/sms` (GET ustawień) działa w v7.x [F1]. Poprawne `POST /rest/tool/sms/send` zgłaszano w 2022 i w listopadzie 2026 [F1], bez podanej wersji. Parametr `polling` w `/tool sms` dodano w v7.16 [D3]. Propozycja robocza dla SPEC: **≥ 7.16** (stabilna) do czasu pomiaru dolnej granicy. | REST: dokumentacja. SMS przez REST: forum. Dolna granica: do pomiaru || 7.24.2 (stable): wszystkie użyte wywołania REST działają. Dolnej granicy nie mierzono. **Potwierdzone dla 7.24.2** (§5.2). |
| W2 | Minimalne polityki grupy dla REST + SMS; czy `send` wymaga `test`/`policy` (SPEC §3.1) | Dokumentacja REST: grupa potrzebuje `rest-api` **i** `api`; `read` do odczytu, `write` do zmian, `test` dla `ping`, `sensitive` do haseł [D2]. Brak `api` daje 500 `not allowed (9)`, brak `rest-api` daje 401 [D2]. Forum: na v7.11 wystarczał `api` bez `rest-api` [F4]; na v7.8 użytkownik z samym `api,rest-api` dostawał „not enough permissions”, pomogło dodanie `local,reboot,read,write,policy,test` [F5]. Dokumentacja SMS nie podaje polityk dla `/tool sms send` ani `inbox` [D3,D4]. Hipoteza: potrzebne `api,rest-api,read,write,test` (w menu `/tool` komendy zwykle wymagają `test`). | dokumentacja (REST), reszta do pomiaru || Odczyt wymaga `read`, wysyłka `test` (sam `write` nie wystarcza), usuwanie ze skrzynki `write`. Brak `api`: 500 `std failure: not allowed (9)`; brak `rest-api`: 401; brak `read`/`test`/`write`: 500 `not enough permissions (9)`. Minimalny zestaw dla tikkera: `api,rest-api,read,write,test`. **Potwierdzone** (§5.3). |
| W3 | Parametry `POST /rest/tool/sms/send` (SPEC §3.2) | Argumenty `/tool sms send`: `port`, `channel`, `phone-number`, `smsc`, `message`, `type` (`class-0`, `class-1`, `ussd`), `status-report-request` (domyślnie `yes`) [D3,D4]. `phone-number`: cyfry, `*`, `#`, litery `abc`; wiodący `+` oznacza typ międzynarodowy [D3]. Działający JSON: `{"port":"lte1","phone-number":"+48…","message":"…"}`; GET z parametrami w URL daje 500 [F1]. Poprawka SPEC: tylko `POST` z `Content-Type: application/json` (bez niego 415 [D2]). Dochodzą opcjonalne `status-report-request`, `smsc`, `channel`. | dokumentacja (parametry), forum (JSON) || `POST` z JSON `{"port","phone-number","message"}` działa, odpowiedź 200. **Potwierdzone** (§5.4). |
| W4 | Długie SMS (>160 znaków), wysyłka wieloczęściowa (SPEC §3.2, §4.6) | Dokumentacja: `message` ma limit 160 znaków, brak opisu wysyłki wieloczęściowej [D3]. Forum (grudzień 2025, modem FG621-EA): tryb tekstowy zwraca „Body too long” dla długich wiadomości [F3]. Wniosek roboczy: RouterOS **nie wysyła** SMS wieloczęściowych, strategia `reject`/`split`/`truncate` z SPEC §4.6 jest obowiązkowa, nie opcjonalna. | dokumentacja + forum; do pomiaru (161/320/500) || > 160 znaków: 400 `failure: body too long` w ok. 15 ms, bez kontaktu z modemem. RouterOS liczy **znaki, nie septety**: 81 znaków rozszerzonych (162 septety) przyjął (200), a telefon dostał nieczytelną wiadomość. **Potwierdzone + nowe ryzyko** (§5.4). |
| W5 | Polskie znaki, UCS-2, `transliterate` (SPEC §4.6) | Dokumentacja: wysyłka tylko GSM-7, „UCS2 not supported”; znaki rozszerzone `^{}\[]~` zajmują 2 miejsca [D3]. Forum: na v7.1.3 „Hellö!” dotarło jako „Hell!”, wsparcie MikroTik: „only ASCII” [F2]; w 2025 tekst Unicode „stripped or corrupted” [F3]. Wniosek roboczy: wysyłka polskich znaków jako UCS-2 **nie jest wspierana**, `transliterate` powinno być domyślnie włączone dla `default_region=PL`, a znaki spoza GSM-7 trzeba wycinać lub zastępować. Pytanie otwarte: co robi RouterOS ze znakami GSM-7 spoza ASCII (np. `é`, `Ø`, `€`)? | dokumentacja + forum; do pomiaru na bieżącej wersji || Znaki spoza GSM-7 (polskie, emoji) są **po cichu wycinane** (200, „Zażółć gęślą jaźń” dochodzi jako „Za gl ja”). Wycinane są też znaki GSM-7 spoza ASCII (é, Ø, Ä, ß, Δ, ¥…), wyjątek: `£`. Znaki rozszerzone `^{}\[~]\|€`, nowa linia i cudzysłowy działają. **Potwierdzone (brak UCS-2), rozszerzone** (§5.4). |
| W6 | Kody błędów (SPEC §3.2: Transient/Permanent/Auth) | Format błędu REST: HTTP ≥ 400 i JSON `{"error":<kod>,"message":"…","detail":"…"}` [D2]. Znane: 401 (brak `rest-api` lub zły login), 500 + `not allowed (9)` / `not enough permissions (9)` (polityki), 415 (brak Content-Type), 400 `Failed to parse json` [D2]. Dla braku SIM, braku zasięgu, złego numeru, zajętego modemu: brak źródeł (500 bez szczegółów w [F1]). | do pomiaru || Zły numer i pusta wiadomość: 500 `Can't send SMS with MBIM: FAILURE (6)` albo `std failure: busy (12)`, czas 0,3–55 s. Złe hasło: 401. Scenariuszy sprzętowych (SIM, PIN, zasięg) nie wykonano. **Częściowo** (§5.5). |
| W7 | Czas odpowiedzi wysyłki, limity czasu (SPEC §3.2, §4.5) | Dokumentacja: wysyłka ma limit 1 minuty, początkowa wymiana AT 2 s [D3]. REST przerywa każde żądanie po 60 s z `400 Session closed`; żądania jednego użytkownika kolejkują się za długą komendą [D2]. Port modemu jest zajęty na czas komendy i nie może być używany równolegle przez inny komponent [D3]. Wnioski: timeout klienta ≥ 65 s, jedna wysyłka naraz na kanał, osobny użytkownik RouterOS na instancję tikkera. Typowy czas odpowiedzi: brak danych. | dokumentacja (limity), do pomiaru (typowy czas) || Typowo 250–560 ms (mediana ok. 315 ms). Pierwsza wysyłka po wybudzeniu radia ok. 50 s. Zły numer: do 55 s. Żądania równoległe RouterOS kolejkuje (ok. 3× dłużej, bez błędów). Błąd 500 po 35 s **mimo doręczenia SMS**. **Potwierdzone + nowe ryzyko** (§5.5, §5.6). |
| W8 | Format `GET /rest/tool/sms/inbox`, timestamp (SPEC §3.2) | Dokumentacja 7.25: pola tylko do odczytu `source`, `phone`, `type` (`class-0`), `timestamp`, `message`, `pdu` [D4]. `timestamp` to czas nadania przez operatora, nie czas routera [D3]. Format tekstowy znacznika, strefa i typ `type` dla zwykłych wiadomości: brak źródeł. **Nowość względem SPEC:** istnieje pole `pdu`, które może pozwolić poprawnie zdekodować UCS-2 i złożyć SMS wieloczęściowe po nagłówku UDH. | dokumentacja (lista pól), do pomiaru (formaty, zawartość `pdu`) || Pola: `.id`, `phone`, `source` (nazwa interfejsu), `timestamp` (`2026-12-02 21:00:15+01:00`, czas z PDU), `type` (zawsze `class-0`), `message`, `pdu` (pełny PDU z adresem SMSC). W `message` każdy znak spoza ASCII to `?`. **Potwierdzone** (§5.7). |
| W9 | Sklejanie wieloczęściowych SMS przychodzących (SPEC §4.3) | Dokumentacja: SMS łączone nie są wspierane, każda część to osobna wiadomość; 16-bitowy Unicode nie jest wspierany, dekodowanie jak GSM-7 [D3]. Forum: polskie znaki w skrzynce są zniekształcone [F3]. Wniosek roboczy: RouterOS zwraca części osobno i psuje UCS-2 w polu `message`. Sklejanie i dekodowanie trzeba robić w tikkerze, najpewniej z pola `pdu` (parsowanie PDU: UDH 0x00/0x08, DCS). Zależy od pomiaru, co zawiera `pdu`. | dokumentacja; do pomiaru (`pdu`) || Części są osobnymi wpisami z tym samym `timestamp`; `pdu` zawiera UDH. Dekoder `internal/sms/pdu` poprawnie odczytał UCS-2, emoji i złożył obie wiadomości wieloczęściowe. **Potwierdzone** (§5.7). |
| W10 | Usuwanie wpisu ze skrzynki: `DELETE …/inbox/{id}` czy `POST …/inbox/remove` (SPEC §3.2) | Dokumentacja REST: DELETE odpowiada komendzie `remove` rekordu, POST wywołuje dowolną komendę konsoli [D2]. Strona `inbox` nie wymienia komend [D4]. Oba warianty powinny działać, do potwierdzenia którą wersją i jakim `.id` (format `*1`). | do pomiaru || `DELETE …/inbox/*1`: 400 `missing or invalid resource identifier`. `POST …/inbox/remove {".id":"*1"}`: 200 (wymaga `write`). Pozostałe `.id` się nie zmieniają. **DELETE obalone, remove potwierdzone** (§5.7). |
| W11 | Zachowanie przy pełnej skrzynce (PLAN T00) | Ustawienia `/tool sms`: `auto-erase` (od 6.44.6; usuwa najstarsze SMS-y, gdy brak miejsca; zastąpiło `keep-max-sms`), `sms-storage` (`modem` lub `sim`, tylko przy AT), `remove-sent-sms-after-send` [D3,D4]. Forum: przy modemach MBIM wysłane SMS-y zapełniają SIM i w końcu blokują wysyłkę [F6]. Zalecenie robocze dla `setup.rsc`: `receive-enabled=yes`, `auto-erase=yes`, `remove-sent-sms-after-send=yes`. | dokumentacja (ustawienia), forum (SIM), do pomiaru (zachowanie) || W 7.24.2 **nie ma `auto-erase`**. `sms-storage=sim`, pojemność SIM 25. Przy pełnej karcie nowy SMS **po cichu usuwa najstarszy**; wysyłka działa dalej. Wysłane SMS-y nie zajmują SIM (`remove-sent-sms-after-send=yes`, modem MBIM). **Zmierzone** (§5.8). |
| W12 | Realna przepustowość wysyłki, domyślny `rate_per_min=6` (SPEC §4.5, §12 pkt 3) | Brak danych. Ograniczenia znane z dokumentacji: jedna wysyłka naraz na port, wysyłka do 60 s [D2,D3]. | do pomiaru || Sekwencyjnie ok. 185–190 SMS/min (10/10 i 30/30), 3 równolegle ok. 200/min; wszystkie 50 doręczone, bez reakcji operatora. Ograniczeniem jest polityka operatora, nie sprzęt. **Zmierzone** (§5.6). |
| W13 | Lista urządzeń LTE z `container` (arch., RAM, nośnik) (PLAN T00) | Patrz sekcja 3. Container wspiera tylko `arm`, `arm64`, `x86` [D5]. Z modeli LTE sprawdzonych na stronach produktów: Chateau LTE12 (ARM, 256 MB), Chateau 5G ax (ARM64, 1 GB), Audience LTE6 (ARM, 256 MB), hAP ax lite LTE6 (ARM, 256 MB), wAP ac LTE kit (ARM, 128 MB) [P1–P5]. Modele MIPS (LtAP LTE6, SXT LTE, KNOT) nie obsługują container [P6–P8]. | dokumentacja (architektury, produkty) || Chateau LTE12: `arm`, 256 MB RAM (ok. 170 MB wolne), pakiet `container` 7.24.2 zainstalowany (288 KiB), flash 16 MB z ok. 570 KiB wolnego: nośnik USB konieczny. **Potwierdzone dla Chateau LTE12** (§5.2). |
| W14 | Procedura `device-mode` (PLAN T00, T41) | `/system/device-mode/update container=yes`, potwierdzenie fizyczne (przycisk reset/mode albo zimny restart), domyślnie 5 min na potwierdzenie (10 s do 1 doby), maks. 3 próby do ponownego zasilenia, po potwierdzeniu restart [D6]. Container wyłączony w trybach advanced, home, basic, włączony w rose [D6]. Wymaga pakietu `container` [D5]. Od 7.17 device-mode jest fabrycznie na urządzeniach [D6]. | dokumentacja; do pomiaru na urządzeniu docelowym || `GET /rest/system/device-mode` działa (200). Procedury nie wykonano. |
| W15 | Minimalna wersja dla `container` i funkcji używanych w T41 (PLAN T41) | Przykład Pi-hole wymaga v7.4beta lub nowszej; `start-on-boot` od v7.6beta6; dane logowania do rejestru od v7.8; wiele adresów na `veth` od v7.11beta5 [D5]. Limity pamięci: `/container/config memory-high`, per kontener `memory-high`/`memory-max` [D5]. Zalecany zewnętrzny nośnik (USB/SATA/NVMe) dla `root-dir` i woluminów, ≥ 100 MB/s i 10 tys. IOPS [D5]. | dokumentacja || Nie mierzono. |
| W16 | Dostęp z kontenera do REST routera przez `veth` (SPEC §2.1, T41) | Dokumentacja podaje wzór `veth` + bridge + NAT [D5], ale nie podaje testu REST z kontenera. Założenie SPEC: `https://172.17.0.1`. Trzeba sprawdzić `ip/service address=`, certyfikat dla IP bramy i brak pętli przez firewall. | do pomiaru || Nie mierzono. |
| W17 | Dodatkowe ryzyka znalezione w researchu (bez numeru w SPEC) | REST buforuje poświadczenia ok. 10 minut: zmiana lub wyłączenie użytkownika nie działa od razu na aktywne sesje [F4]. `/tool sms` niedostępne na smips [D4]. Do odbioru wymagany jest `secret` i `receive-enabled=yes` [D3]; wartość tego, jak `secret` wpływa na wysyłkę przez REST, jest niejasna (post w [F1] wspomina parametr `password`). | do pomiaru || Buforowanie potwierdzone: zmiana polityk grupy nie działa na zalogowanego wcześniej użytkownika nawet po wyłączeniu i włączeniu `www-ssl`; nowy użytkownik działa od razu. `secret` istnieje (REST zwraca `secret` i `sim-pin`, `print` w konsoli ich nie pokazuje). W RouterOS 7 nie ma `/interface lte info` (REST: 400), jest `monitor`. **Potwierdzone** (§5.3, §5.9). |

## 2. Wpływ na SPEC (propozycje zmian po T00)

Stan po pomiarach z 2026-12-02 (sekcja 5). „(pomiar)” oznacza potwierdzenie na Chateau LTE12 z RouterOS 7.24.2.

1. §3.2 Wysyłka: wyłącznie `POST` z `Content-Type: application/json` (pewne). Timeout HTTP klienta 65–70 s (pomiar: wysyłka trwa do 55 s).
2. §4.6 Kodowanie: RouterOS wysyła tylko GSM-7 i tylko do 160 znaków (pomiar).
   - `max_segments` dla konektora `routeros-rest` ma domyślnie wartość 1; > 160 znaków daje 400 `failure: body too long`.
   - RouterOS liczy znaki, nie septety: tikker musi sam liczyć septety (znaki rozszerzone ×2) i odrzucać > 160 (pomiar: 162 septety dochodzą uszkodzone).
   - Znaki spoza ASCII, znaków rozszerzonych GSM i `£` są wycinane bez błędu, także z podstawowej tablicy GSM-7 (pomiar). `transliterate` ma być domyślnie włączone, a dla pozostałych znaków zbiór „bezpiecznych” musi być węższy niż GSM-7.
   - Strategia dla tekstu > 160 znaków (`reject`/`split`/`truncate`) jest wymagana, nie warunkowa.
   - Licznik segmentów w UI nadal jest użyteczny jako informacja, ale nie jako obietnica wysyłki.
3. §4.3 Odbiór: dekodowanie z pola `pdu` (UCS-2, UDH i składanie części) jest konieczne: `message` zamienia znaki spoza ASCII na `?` i nie skleja części (pomiar). `pdu` zawiera adres SMSC (`FormatWithSMSC`).
4. §3.1 Wymagania: `receive-enabled=yes`, `remove-sent-sms-after-send=yes`; **`auto-erase` nie istnieje w 7.24.2** (pomiar), a przy pełnej karcie SIM RouterOS sam usuwa najstarszy wpis. Polityki grupy `api,rest-api,read,write,test` (pomiar). Wersja ≥ 7.16 (wstępnie; 7.24.2 potwierdzona).
5. §3.2 Błędy: 401 (zły login, brak `rest-api`) i 500 `not allowed (9)` / `not enough permissions (9)` jako `Auth`; 400 `body too long` jako `Permanent`; 500 `Can't send SMS with MBIM: FAILURE (6)` i `busy (12)` bez rozróżnienia przyczyny (pomiar). Brak SIM i zasięgu: nie zmierzono.
6. §3.2 i ADR 0002: błąd wysyłki zwrócony po długim czasie (pomiar: 500 po 35 s przy doręczonym SMS) trzeba traktować jako niejednoznaczny (możliwy duplikat), a `busy (12)` nie ponawiać bez ograniczeń (nieistniejący numer blokuje kanał na ok. 55 s na próbę). Zmiana klasyfikacji w konektorze to zadanie L3.
7. §4.5 Limity: żądania równoległe RouterOS kolejkuje sam (pomiar); jedna wysyłka naraz na kanał nadal jest właściwa. Sprzęt pozwala na ok. 190 SMS/min, więc `rate_per_min` chroni przed blokadą operatora, nie przed modemem. Osobny użytkownik RouterOS na instancję tikkera.
8. Dokumentacja: zmiana polityk użytkownika działa z opóźnieniem nawet po restarcie `www-ssl` (pomiar); najprościej utworzyć nowego użytkownika.
9. §2.1 Tryby wdrożenia: tabela modeli (sekcja 3) i uwaga o nośniku zewnętrznym dla `container` (Chateau LTE12: ok. 570 KiB wolnego flasha).
10. Opcjonalny backlog: konektor oparty o `/interface/lte/at-chat` (PDU, UCS-2, UDH) jako obejście ograniczeń `/tool sms send`. Forum zgłasza „device inactive” przy próbie PDU [F3], więc to tylko eksperyment z listy kontrolnej, nie plan.

## 3. Popularne urządzenia LTE MikroTik

Dane z oficjalnych stron produktów (pobrane 2026-11-19), chyba że zaznaczono inaczej. „Container” = architektura jest na liście wspieranych (`arm`, `arm64`, `x86`) [D5], co **nie** oznacza, że producent testował container na tym modelu. Pamięć flash jest mała, więc dla `root-dir` potrzebny jest nośnik zewnętrzny albo użycie NAND z zastrzeżeniami (dokumentacja odradza pamięć wbudowaną [D5]).

| Model | CPU / architektura | RAM | Flash | USB | Modem | Container? | Uwagi |
|---|---|---|---|---|---|---|---|
| Chateau LTE12 | IPQ-4019, ARM 32-bit [P1] | 256 MB | 16 MB | 1× USB-A | LTE Cat 12 | architektura tak | USB pozwala dodać pendrive/SSD |
| Chateau 5G ax | IPQ-6010, ARM64 [P2] | 1 GB | 128 MB NAND | 1× USB-A | 5G NSA/SA, Cat 20 | tak, najlepszy kandydat | |
| Audience LTE6 kit | IPQ-4019, ARM 32-bit [P3] | 256 MB | 128 MB NAND | brak w opisie | LTE Cat 6 | architektura tak | brak USB: nośnik tylko wbudowany |
| hAP ax lite LTE6 | IPQ-5010, ARM 32-bit [P4] | 256 MB | 128 MB NAND | tylko zasilanie USB-C | LTE Cat 6 | architektura tak | brak portu danych USB |
| wAP ac LTE kit | IPQ-4018, ARM 32-bit [P5] | 128 MB | 16 MB | brak w opisie | R11e-LTE (wg kodu produktu, niepotwierdzone) | architektura tak, ale mało RAM i flash | praktycznie tryb serwerowy |
| LtAP LTE6 kit | MT7621A, MMIPS [P6] | 128 MB | 16 MB | 1× USB-A | LTE Cat 6 w miniPCIe | **nie** (MMIPS) | tryb serwerowy |
| LtAP (strona `ltap`) | MT7621A, MMIPS [P7] | 128 MB | 16 MB | 1× USB-A | slot(y) miniPCIe, bez modemu w zestawie | **nie** | |
| SXT LTE kit | QCA9531, MIPSBE [P8] | 64 MB | 16 MB | brak | LTE Cat 4 | **nie** | tryb serwerowy |
| KNOT | QCA9531, MIPSBE [P9] | 64 MB | 128 MB NAND | brak | NB-IoT/Cat-M | **nie**; NB-IoT/Cat-M raczej bez SMS (niezweryfikowane) | |
| Chateau LTE18 ax, Chateau LTE6, wAP LTE kit, LHG LTE, R11e-LTE6 w RB-ach | niesprawdzone w tej sesji | | | | | niezweryfikowane | sprawdzić na mikrotik.com przed rekomendacją |

Uwagi:
- Tryb serwerowy (tikker poza routerem, łączący się przez LAN/VPN) działa z **każdym** modelem, także MIPS. Container to wygoda, nie wymóg.
- hEX Refresh (EN7562CT) obsługuje tylko obrazy arm32v5 [D5]. To nie jest urządzenie LTE, ale jeśli ktoś użyje go jako hosta kontenera z zewnętrznym modemem, trzeba zbudować `GOARM=5`.
- `/tool sms` nie jest dostępne na smips [D4]. Czy modele MIPSBE/MMIPS mają inne ograniczenia SMS: do pomiaru, jeśli ktoś takie ma.
- RAM 128 MB razem z RouterOS to mało na container (cel SPEC: RSS ≤ 40 MB). Dla 256 MB i więcej powinno wystarczyć, do potwierdzenia pomiarem.

## 4. Źródła

Dokumentacja oficjalna (strony „frozen” help.mikrotik.com przekierowują do manual.mikrotik.com):

- [D1] REST API, help.mikrotik.com: https://help.mikrotik.com/docs/spaces/ROS/pages/47579162/REST+API (wersja 7.1beta4, usługa `www` od 7.9, timeout 60 s, mapowanie metod HTTP).
- [D2] REST API, manual 7.25: http://manual.mikrotik.com/docs/7.25/developer-guides/rest-api/ (polityki `rest-api` i `api`, format błędów, Content-Type, kolejkowanie żądań).
- [D3] SMS, manual 7.25: http://manual.mikrotik.com/docs/7.25/mobile-networking/sms/ (parametry, GSM-7, 160 znaków, brak SMS łączonych, ustawienia, `polling` od 7.16, `auto-erase`).
- [D4] CLI `/tool sms`, manual 7.25: http://manual.mikrotik.com/docs/7.25/cli-reference/tool/sms/ oraz `…/sms/send/` i `…/sms/inbox/` (listy argumentów i pól, bez opisów; warunek `!smips`).
- [D5] Container: https://help.mikrotik.com/docs/spaces/ROS/pages/84901929/Container
- [D6] Device-mode: https://help.mikrotik.com/docs/spaces/ROS/pages/93749258/Device-mode

Forum MikroTik (zgłoszenia użytkowników, bez gwarancji):

- [F1] REST API - Send SMS: https://forum.mikrotik.com/t/rest-api-send-sms/156178 (GET daje 500, poprawny jest JSON POST).
- [F2] Sending SMS with GSM7 characters: https://forum.mikrotik.com/t/sending-sms-with-gsm7-characters/156020 (RBSXTR, v7.1.3, znaki spoza ASCII gubione).
- [F3] SMS Unicode/UCS-2 i długie SMS w trybie PDU: https://forum.mikrotik.com/t/how-to-send-receive-sms-with-unicode-utf-8-ucs-2-and-long-sms-160-chars-on-mikrotik-pdu-mode-gives-device-inactive/266951 (FG621-EA, grudzień 2025, wątek bez odpowiedzi).
- [F4] rest-api policy: https://forum.mikrotik.com/t/rest-api-policy/169084 (v7.11, buforowanie poświadczeń ok. 10 min).
- [F5] Dedicated user can't access API: https://forum.mikrotik.com/t/dedicated-user-cant-access-api/166242 (v7.8; informacja z fragmentu wyników wyszukiwania, strony nie pobrano w całości).
- [F6] How to send SMS via AT-CHAT: https://forum.mikrotik.com/t/how-to-send-sms-via-at-chat/183872 (SMS-y zapełniają SIM w MBIM; informacja z fragmentu wyników wyszukiwania).

Strony produktów mikrotik.com:

- [P1] https://mikrotik.com/product/chateau_lte12
- [P2] https://mikrotik.com/product/chateau_5g_ax
- [P3] https://mikrotik.com/product/audience_lte6_kit
- [P4] https://mikrotik.com/product/hap_ax_lite_lte6
- [P5] https://mikrotik.com/product/wap_ac_lte_kit
- [P6] https://mikrotik.com/product/ltap_lte6_kit
- [P7] https://mikrotik.com/product/ltap
- [P8] https://mikrotik.com/product/sxt_lte_kit
- [P9] https://mikrotik.com/product/knot

Nie sprawdzono (poza zasięgiem tej sesji): changelogi RouterOS pod kątem poprawek SMS (jedyny trafiony wpis dotyczył
usunięcia SMS na smips w 7.15beta), sam `help.mikrotik.com` dla strony SMS (zwróciła inną stronę), wątki forum poza wymienionymi.

## 5. Pomiary 2026-12-02: Chateau LTE12, RouterOS 7.24.2

### 5.1 Zakres i zastrzeżenia

- Wykonano sekcje 0–4 checklisty (bez 3.5 w części sprzętowej). Nie wykonano: scenariuszy braku SIM, SIM z PIN-em
  i braku zasięgu (odłożone decyzją właściciela), sekcji 5 (kontener) i 6 (PDU przez `at-chat`).
- Zrzuty z narzędzia `probe` zostały u wykonującego pomiary i nie trafiły do repozytorium: pole `pdu` zawiera
  niezamaskowany numer nadawcy (błąd narzędzia, §5.10). Przykłady PDU w §5.7 mają numer nadawcy zamieniony na fikcyjny.
- Wszystkie wyniki dotyczą jednego egzemplarza, jednego modemu i jednego operatora. Inne modemy (zwłaszcza AT zamiast
  MBIM) mogą zachowywać się inaczej.

### 5.2 Urządzenie

| Parametr | Wartość |
|---|---|
| Model | Chateau LTE12 (RBD53G-5HacD2HnD) |
| RouterOS | 7.24.2 (stable), pakiety `routeros`, `wireless`, `container` |
| CPU / architektura | ARM, 4 rdzenie, 672 MHz, `arm` |
| RAM | 256 MiB, ok. 170 MiB wolne bez kontenera |
| Flash | 16 MiB, ok. 570 KiB wolne |
| Modem | Quectel EG12-EA, firmware EG12EAPAR01A13M4G, **tryb MBIM** (komunikaty błędów „Can't send SMS with MBIM”) |
| `/port` | `usb1`, 2 kanały: port AT modemu (działa `at-chat`), nie jest używany przez `/tool sms` (`port=lte1`) |
| Operator | Orange Polska |
| `/tool sms` | `port=lte1`, `channel=0`, `receive-enabled=yes`, `remove-sent-sms-after-send=yes`, `sms-storage=sim`, `polling=no`, `allowed-number` puste; brak `auto-erase` |

Przy pierwszym odczycie modem miał `status: radio off`, a `/tool sms` `status: off`. Po włączeniu radia `/tool sms`
przeszło w `running`; pierwsza wysyłka trwała wtedy ok. 50 s, kolejne ułamek sekundy.

### 5.3 Polityki grupy (W2, W17)

Każdy zestaw testowano na **nowym** użytkowniku we własnej grupie. Zmiana polityk istniejącej grupy nie działała
na użytkownika, który już logował się przez REST, także po `/ip service disable www-ssl` i `enable`
(obserwowano przez kilka minut). Pierwsze próby na jednym użytkowniku dały więc fałszywe wyniki i odrzucono je.

| Polityki | Odczyty (`GET`, `monitor`) | `ping` | `POST /tool/sms/send` | `POST /tool/sms/inbox/remove` |
|---|---|---|---|---|
| `api,rest-api` | 500 `not enough permissions (9)` | 500 | 500 | – |
| `api,rest-api,read` | 200 | 500 | 500 | – |
| `api,rest-api,read,test` | 200 | 200 | **200** | 500 `not enough permissions (9)` |
| `api,rest-api,read,write` | 200 | 500 | **500** | – |
| `api,rest-api,read,write,test` | 200 | 200 | 200 | **200** |
| `rest-api,read,write,test` | 500 `std failure: not allowed (9)` | 500 | 500 | – |
| `api,read,write,test` | 401 `Unauthorized` | 401 | 401 | – |

Wniosek: tikker potrzebuje `api,rest-api,read,write,test` (`test` do wysyłki, `write` do usuwania ze skrzynki).

### 5.4 Wysyłka i kodowanie (W3, W4, W5)

| Przypadek | HTTP | Na telefonie |
|---|---|---|
| ascii-short, ascii-160 | 200 | poprawnie, 1 wiadomość |
| ascii-161, ascii-320, ascii-500 | 400 `failure: body too long` (13–18 ms) | nic |
| pl-short `Zażółć gęślą jaźń` | 200 | `Za gl ja` |
| pl-70, pl-71 | 200 | polskie znaki wycięte, reszta w 1 wiadomości |
| gsm7-accents (`éèùìòÇØøÅåΔΦ…¥£¤¡`) | 200 | tylko `£` |
| gsm-ext-short `^ { } \ [ ~ ] \| €` | 200 | poprawnie |
| gsm-ext-80 (80 × `{`, 160 septetów) | 200 | poprawnie, 1 wiadomość |
| gsm-ext-81 (81 × `{`, 162 septety) | **200** | **„Nie można wczytać pliku”** (wiadomość nieczytelna) |
| emoji | 200 | emoji wycięte |
| newline z cudzysłowami | 200 | poprawnie |

Wnioski:
- RouterOS sprawdza limit 160 **znaków**, nie septetów. Tekst ze znakami rozszerzonymi powyżej 160 septetów przechodzi
  z 200 i dociera uszkodzony. Tikker musi sam liczyć septety (znaki rozszerzone ×2) i odrzucać > 160.
- Bezpieczny zbiór znaków dla `routeros-rest`: ASCII drukowalne, nowa linia, znaki rozszerzone GSM i `£`.
  Pozostałe znaki (także z podstawowej tablicy GSM-7) RouterOS wycina bez błędu, więc transliteracja albo odrzucenie
  musi nastąpić w tikkerze.

### 5.5 Błędy (W6)

| Scenariusz | HTTP | Czas | `detail` | SMS wyszedł? |
|---|---|---|---|---|
| numer `12` | 500 | 0,3 s | `failure: Can't send SMS with MBIM: FAILURE (6)` | nie |
| numer `+48` | 500 | 55 s | `failure: Can't send SMS with MBIM: std failure: busy (12)` | nie |
| numer `abc` (zaraz po `+48`) | 500 | 35 s | `… FAILURE (6)` | nie |
| numer `+4800000000000` | 500 | 55 s | `… std failure: busy (12)` | nie |
| pusta wiadomość | 500 | 5,7 s | `… FAILURE (6)` | nie |
| poprawny numer, zaraz po `busy (12)` | 500 | **35 s** | `… FAILURE (6)` | **tak** |
| kolejne poprawne wysyłki | 200 | 0,3–0,8 s | – | tak |
| > 160 znaków | 400 | 15 ms | `failure: body too long` | nie |
| złe hasło | 401 | 0,3 s | (`message`: `Unauthorized`) | – |

Wnioski:
- Komunikat `FAILURE (6)` nie mówi, co się stało. `busy (12)` nie oznacza zajętości przez inne żądanie
  (test równoległy w §5.6 nie dał żadnego `busy`), tylko pojawia się przy nieistniejącym numerze po ok. 55 s.
- Wysyłka na nieistniejący numer zajmuje modem dłużej niż samo żądanie. Następne żądanie kończy się błędem po
  35 s, chociaż SMS wychodzi. **Błąd 500 po długim czasie trzeba traktować jak wynik niejednoznaczny**
  (możliwy duplikat przy ponowieniu, ADR 0002), a nie jak zwykły błąd przejściowy.
- Modem wraca do normy sam, bez restartu interfejsu.

### 5.6 Przepustowość (W7, W12)

| Przebieg | Wynik | Czas jednej wysyłki | Tempo |
|---|---|---|---|
| 10 sekwencyjnie | 10/10 | 252–447 ms (mediana 315) | ok. 185/min |
| 30 sekwencyjnie | 30/30 | 249–561 ms, bez trendu wzrostowego | ok. 190/min |
| 10, 3 równolegle | 10/10 | 413–1052 ms | ok. 200/min |

Wszystkie 50 wiadomości doręczono, operator nie zareagował. RouterOS kolejkuje równoległe żądania sam, bez błędów.
Domyślne `rate_per_min=6` wynika więc z ostrożności wobec operatora, a nie z ograniczeń sprzętu.

### 5.7 Skrzynka odbiorcza (W8, W9, W10)

Wysłano z telefonu 5 wiadomości; skrzynka miała 7 wpisów (dwie wiadomości po 2 części).

| Wpis | Wiadomość | `message` z RouterOS | Tekst z `pdu` (dekoder tikkera) |
|---|---|---|---|
| `*1` | GSM-7 | `test ascii` | `test ascii` |
| `*2` | UCS-2 | `Za???? g??l? ja??` | `Zażółć gęślą jaźń` |
| `*3`, `*4` | GSM-7, 2 części (ref 152) | 153 + 146 znaków, osobno | złożone w 1 wiadomość |
| `*5`, `*6` | UCS-2, 2 części (ref 153) | `t?st t?st…` | złożone: `tęst tęst …` |
| `*7` | UCS-2 z emoji | `test??` | `test😁` |

- `timestamp` ma format `2006-01-02 15:04:05-07:00` i jest równy znacznikowi SMSC z PDU.
- `source` to nazwa interfejsu (`lte1`), `phone` to numer nadawcy, `type` jest zawsze `class-0`.
- `pdu` zawiera pełny PDU z adresem SMSC na początku. `FormatAuto` w `internal/sms/pdu` wybrał ten wariant
  dla wszystkich wpisów; konektor może używać `FormatWithSMSC`.
- `DELETE /rest/tool/sms/inbox/*1` zwraca 400 `missing or invalid resource identifier`.
  `POST /rest/tool/sms/inbox/remove` z `{".id":"*1"}` działa (z polityką `write`). Pozostałe `.id` się nie zmieniły.

PDU (numer nadawcy zamieniony na fikcyjny `+48500000000`, adres SMSC operatora bez zmian):

```
*1 07918405210077F7040B918405000000F00000622120120051400AF4F29C0E0ACFC7E934
*2 07918405210077F7040B918405000000F000086221201200924022005A0061017C00F301420107002000670119015B006C01050020006A0061017A0144
*3 07918405210077F7440B918405000000F0000062212012102540A0050003980201E8E5391D442FCFE9207A794E07D1CB733A885E9ED341F4F29C0EA297E77410BD3CA783E8E5391D442FCFE9207A794E07D1CB733A885E9ED341F4F29C0EA297E77410BD3CA783E8E5391D442FCFE9207A794E07D1CB733A885E9ED341F4F29C0EA297E77410BD3CA783E8E5391D442FCFE9207A794E07D1CB733A885E9ED341F4F29C0EA297E7
*4 07918405210077F7440B918405000000F000006221201210254099050003980202E8207A794E07D1CB733A885E9ED341F4F29C0EA297E77410BD3CA783E8E5391D442FCFE9207A794E07D1CB733A885E9ED341F4F29C0EA297E77410BD3CA783E8E5391D442FCFE9207A794E07D1CB733A885E9ED341F4F29C0EA297E77410BD3CA783E8E5391D442FCFE9207A794E07D1CB733A885E9ED341F4F29C0EA297E774
*5 07918405210077F7440B918405000000F00008622120122072408C0500039902010074011900730074002000740119007300740020007401190073007400200074011900730074002000740119007300740020007401190073007400200074011900730074002000740119007300740020007401190073007400200074011900730074002000740119007300740020007401190073007400200074011900730074002000740119
*6 07918405210077F7440B918405000000F00008622120122072401E050003990202007300740020007401190073007400200074011900730074
*7 07918405210077F7040B918405000000F00008622120122033400C0074006500730074D83DDE01
```

### 5.8 Pełna skrzynka (W11)

- `AT+CPMS?` przez `at-chat`: `"SM",6,25` przy 6 wpisach w skrzynce, czyli pojemność SIM to 25 wiadomości.
  Po ponad 90 wysyłkach w trakcie testów wysłane SMS-y nie zajmowały miejsca (`remove-sent-sms-after-send=yes`).
- Po 22 dodatkowych wiadomościach z telefonu: 24 z 25 zajętych. Każdy kolejny przychodzący SMS usuwał
  najstarszy wpis, bez błędu w REST i konsoli. Wysyłka przy pełnej karcie działała.
- Wniosek: przy działającym tikkerze (odczyt co 15 s, usuwanie po zapisaniu) nic nie ginie. Jeśli tikker nie
  działa, a przyjdzie więcej niż ok. 25 SMS-ów, najstarsze (także pojedyncze części wiadomości wieloczęściowych)
  przepadają bez śladu.

### 5.9 Inne obserwacje

- `/interface lte info` nie istnieje w RouterOS 7 (konsola: `bad command name`, REST: 400). Stan modemu daje
  `/interface lte monitor lte1 once`.
- `/tool sms print` w konsoli nie pokazuje `secret` ani `sim-pin`; REST zwraca oba pola.
- Na Windows PowerShell 5.1 pusty argument (`-message ''`) nie dociera do programu; trzeba pisać `'-message='`.

### 5.10 Błędy narzędzia `probe` do poprawienia

1. `source` (nazwa interfejsu) jest maskowane jako numer telefonu.
2. `free-memory` i `total-memory` (9 cyfr) są maskowane jako numery telefonu.
3. W `summary.json` przy `-keep-inbox-bodies` pole `note` nadal mówi, że treść jest zasłonięta.
4. Numery nadawcy i SMSC wewnątrz `pdu` nie są maskowane przy `-keep-inbox-bodies`.
5. Pole `message` w treści błędu REST dla ścieżek skrzynki jest maskowane jak treść SMS.
