# ADR 0005: Modemy USB jako porty szeregowe (`/port` + `ppp-client`)

- Status: proponowana (wymaga akceptacji człowieka, zadanie T60)
- Data: 2026-12-02
- Powiązane: PLAN §6 (T60–T68), SPEC §3, §4.1, ADR 0001, ADR 0002

## Kontekst

tikker zakłada dziś, że kanał to interfejs `/interface lte` (`lte1`). Routery bez wbudowanego modemu (np. hEX)
obsługują modemy USB (np. Huawei E3372 w trybie „stick”, starsze modemy 3G) jako **port szeregowy**: modem pojawia
się w `/port` (np. `usb2`) z kilkoma kanałami (tty), a połączenie danych zestawia `/interface ppp-client`
(`port=usb2 data-channel=0 info-channel=…`). RouterOS wysyła i odbiera SMS przez taki port: `/tool sms` ma parametry
`port` i `channel`, a `/tool sms send` przyjmuje `port` i `channel`. Kanał SMS musi być inny niż kanał danych
aktywnego `ppp-client`, bo kanał danych jest zajęty przez sesję PPP [WERYFIKACJA].

Obecny konektor `routeros-rest` czyta stan wyłącznie z `/interface/lte` i `/interface/lte/monitor`, więc port `usb2`
kończy się `ErrUnknownPort` (`Permanent`), kanał przechodzi w `down` i nic nie jest wysyłane.

Modemy w trybie HiLink (ethernet/RNDIS z własnym routerem) nie dają RouterOS dostępu do SMS – nie są objęte tym ADR.

## Decyzja

1. **Rodzaj portu wykrywa konektor, nie model danych.** `Channel.port` pozostaje nazwą z RouterOS. Konektor szuka jej
   najpierw w `/interface/lte` (port LTE), potem w `/port` (port szeregowy). Nie dodajemy pola `port_kind` do kanału:
   ta sama nazwa nie może być jednocześnie interfejsem LTE i portem szeregowym, a rodzaj mógłby się rozjechać
   z rzeczywistością po wymianie modemu.
2. **Numer kanału modemu w kanale tikkera:** nowe pole `modem_channel` (liczba 0–15 albo `null`). `null` oznacza
   domyślny kanał routera (`/tool sms channel`). Dla portu LTE pole musi być `null`.
   - `Send` dodaje `"channel": "<n>"` do `/tool/sms/send` tylko przy `modem_channel != null`. Brak dodatkowych
     zapytań przed wysyłką (ADR 0002: jedna wysyłka na port, krótka ścieżka krytyczna).
   - Błędną konfigurację wykrywa `Health` i zwraca błąd `Permanent` (kanał `down` z czytelnym powodem):
     `modem_channel` ustawiony dla portu LTE (`ErrModemChannelOnLTE`) albo efektywny kanał SMS
     (`modem_channel ?? /tool sms channel`) równy `data-channel` włączonego `ppp-client` na tym porcie
     (`ErrModemChannelConflict`).
3. **Zdrowie portu szeregowego.** `Health` używa tylko odczytów konfiguracji i stanu, bez komend AT:
   - `GET /port`: port istnieje (inaczej `ErrUnknownPort`, jak dziś), `inactive`/brak urządzenia → `Running=false`;
   - `GET /interface/ppp-client`: powiązany klient (po `port`), jego `data-channel`, `info-channel`, `disabled`, `running`
     – tylko do wykrycia konfliktu i do opisu w `Probe`; stan PPP **nie** decyduje o zdrowiu kanału SMS
     (SMS działa bez sesji danych);
   - `ppp-client info` (operator, technologia, siła sygnału) wysyła komendy AT na kanał info i może zakłócać modem
     [WERYFIKACJA], więc jest za opcją konektora `SerialInfo` (domyślnie wyłączoną do T68). Bez niej konektor
     zwraca `ChannelHealth{Running: true, RegistrationUnknown: true}`.
   - Health checker traktuje `Running && RegistrationUnknown` jako `ok` (bez operatora i sygnału). Problemy z siecią
     ujawnią się błędami wysyłki (raportowanymi do checkera jak dziś).
4. **`Probe` i test urządzenia** zwracają porty szeregowe osobno (`DeviceTestResult.serial_ports`): nazwa, liczba
   kanałów, `used-by`, powiązany `ppp-client` z kanałami danych/info, sugerowany kanał SMS (najniższy kanał różny od
   kanału danych i info) oraz istniejący kanał tikkera. `lte_ports` bez zmian (kompatybilność wsteczna).
5. **Skrzynka odbiorcza.** RouterOS ma jedną skrzynkę i jeden port odbiorczy (`/tool sms port`, `channel`). Reguła
   z T12 obowiązuje bez zmian: wpisy bez pola `port` należą do portu z `/tool sms`; dodatkowo, gdy kanał tikkera ma
   `modem_channel`, musi on być równy `/tool sms channel`, inaczej kanał dostaje pustą listę.
6. **Możliwości** portu szeregowego są takie same jak LTE w `routeros-rest` (GSM-7, 1 segment) – ograniczenie
   pochodzi z `/tool sms send`, nie z modemu.
7. **Konektor `agent`** odrzuca `Send`, `FetchInbox` i `Health` dla kanału z `modem_channel != null` błędem `Permanent`
   do czasu osobnego zadania (skrypt agenta musiałby przekazywać `channel`).

## Konsekwencje

- Zmiana kontraktu jest addytywna (nowe pole opcjonalne, nowa tablica w wyniku testu) – istniejący klienci działają.
- Kanał szeregowy bez `SerialInfo` nie pokazuje sygnału ani operatora; stan `ok` znaczy „port istnieje i nie ma
  konfliktu”, a nie „modem zarejestrowany w sieci”. UI musi to jasno opisać.
- Kolejne zapytania w `Health` (`/port`, `/interface/ppp-client`, `/tool/sms`) dla kanałów szeregowych. Kanałów jest
  mało, a odstęp health-checku duży, więc koszt jest pomijalny.
- Nowe punkty [WERYFIKACJA] (T68): pola `/port` w REST (`name`, `channels`, `used-by`, `inactive`), pola
  `/interface/ppp-client` (`port`, `data-channel`, `info-channel`), przyjmowanie `channel` w `/tool/sms/send`
  jako liczby lub tekstu, błąd przy wysyłce na kanale danych, wpływ `ppp-client info` na sesję PPP, zachowanie
  `/tool sms` po odłączeniu modemu USB.

## Rozważane alternatywy

- **Port zakodowany w nazwie (`usb2:3`).** Bez zmiany schematu, ale łamie wzorzec nazwy portu w API, myli UI i wymaga
  parsowania w każdym miejscu. Odrzucone.
- **Pole `port_kind` w kanale.** Jawne, ale zdublowane z tym, co wie router; wymaga migracji danych i walidacji przy
  wymianie modemu. Odrzucone na rzecz wykrywania w konektorze.
- **Zdrowie na podstawie `ppp-client running`.** Mylące: SMS działa bez sesji danych, a modem bez PPP (tylko SMS)
  byłby zawsze `down`. Odrzucone.
