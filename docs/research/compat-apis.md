# Warstwy zgodności API: research specyfikacji Twilio i SMSEagle (C00)

Dokument zbiera wyniki badania specyfikacji zewnętrznych API dla warstwy zgodności z [PLAN §7](../PLAN.md#7-warstwy-zgodności-api-twilio-smseagle-smtpsms):
**Twilio Programmable Messaging API (`2010-04-01`)** oraz **SMSEagle API (v2 i v1)**.
Stanowi wejście do ADR 0006 i kontraktów `api/compat/` (zadanie **C01**) oraz zadań implementacyjnych **C10–C23** i analizy **C30**.

## Metodologia i statusy

- Research wykonano 2026-12-02 i zweryfikowano w przeglądzie krzyżowym (Codex) przeciw oficjalnym źródłom: dokumentacji Twilio (`twilio.com/docs`), oficjalnym repozytoriom SDK Twilio (`twilio-python`, `twilio-node`, `twilio-php`), publicznej dokumentacji SMSEagle API v1 (`smseagle.eu/apiv1/`), przykładom producenta, podręcznikowi NXS 6.30, notatkom wydań firmware oraz oficjalnym integracjom SMSEagle (szablon Zabbix `smseagle-zabbix-v2`, poradnik n8n).
- Interaktywna referencja SMSEagle API v2 (`smseagle.eu/docs/apiv2/`) nie udostępniła surowej specyfikacji OpenAPI do ekstrakcji, a podczas C00 nie testowano żywego konta Twilio ani fizycznego urządzenia SMSEagle.
- Każda informacja, której **nie udało się potwierdzić dosłownie** w autorytatywnym źródle (np. bezpośredni schemat z pliku OpenAPI konkretnego firmware SMSEagle lub zachowanie brzegowe), jest oznaczona znacznikiem **`[WERYFIKACJA]`** i zebrana w [sekcji 4](#4-zestawienie-punktów-weryfikacja). Podczas przeglądu krzyżowego potwierdzono i usunięto dawne punkty `W-TW-01` (ścieżki `.json` w SDK Twilio) oraz `W-SE-10` (opublikowane próbki odczytu v1 w `/apiv1/`), a dopisano nowe punkty `W-SE-13` i `W-SE-14`.
- Przykładowe ładunki i wektory testowe znajdują się w [`testdata/compat/`](../../testdata/compat/). Wszystkie numery, tokeny, SID-y i domeny w fiksturach są syntetyczne (zanonimizowane); fikstury bez potwierdzenia wire (w szczególności odpowiedzi SMSEagle v2) są jawnie oznaczone jako **SYNTHETIC** i **`[WERYFIKACJA]`**.
- Zakres wyłączeń wg decyzji właściciela ([PLAN §7.1](../PLAN.md#71-decyzje-właściciela-2026-12-02-wejście-do-adr-0006)): poza zakresem tikkera są MMS, Messaging Services, status `delivered` (do czasu raportów doręczenia), konta podrzędne oraz auto-odpowiedzi TwiML.

---

## 1. Twilio Programmable Messaging API (`2010-04-01`)

### 1.1 Transport, ścieżki i uwierzytelnianie

- **Bazowy prefiks Twilio (potwierdzony w dokumentacji i SDK):** `/2010-04-01/Accounts/{AccountSid}/Messages.json` (zasób listy) oraz `/2010-04-01/Accounts/{AccountSid}/Messages/{MessageSid}.json` (pojedyncza wiadomość) [T1, T2, T16, T17].
  - Oficjalne implementacje zasobu Messages w **`twilio-python`** (`twilio/rest/api/v2010/account/message/__init__.py`) oraz **`twilio-node`** (`src/rest/api/v2010/account/message.ts`) jawnie definiują ścieżki wire **`Messages.json`** i **`Messages/{Sid}.json`** [T16, T17]. Kontrakt C01 musi objąć te ścieżki.
  - W tikkerze (PLAN §7.1 pkt 3): główny prefiks `/compat/twilio/2010-04-01/…` oraz opcjonalny alias w korzeniu `/2010-04-01/…`.
  - Sufiks `.json` wymusza odpowiedź JSON (`application/json`). Obsługa ręcznie budowanych URL-i bez sufiksu `.json` (w Twilio domyślnie zwracających XML) jest odrębną, lokalną decyzją zgodnościową w ADR 0006 (C01).
- **Uwierzytelnianie:** HTTP Basic Auth (`Authorization: Basic <base64(AccountSid:AuthToken)>`) [T3].
  - W tikkerze (PLAN §7.1 pkt 1): nazwa użytkownika to deterministyczny `AccountSid` (`AC` + 32 znaki hex z ID tokenu), hasło to token API `tkr_…` z zakresem `sms:send`/`sms:read`; `{AccountSid}` w ścieżce musi pasować do tokenu.
- **Format żądań `POST`:** `application/x-www-form-urlencoded` (oficjalne SDK wysyłają formularz URL-encoded, nie JSON) [T1].
- **Daty i nagłówki HTTP:**
  - Pola dat w zasobie Message (`date_created`, `date_sent`, `date_updated`) używają formatu **RFC 2822 w strefie GMT/UTC** (`+0000`), np. `"Thu, 24 Aug 2023 05:01:45 +0000"` [T1, T2]. W Go odpowiada to stałej `time.RFC1123Z` (z dniem miesiąca dwucyfrowym `02`, np. `Mon, 02 Jan 2006 15:04:05 -0700`, w UTC `+0000`) — jeśli dopełnianie dnia zerem (`02` vs `2`) ma być wymaganiem kontraktowym, należy to potwierdzić na realnej odpowiedzi Twilio (`[WERYFIKACJA: W-TW-02]`).
  - Standardowy nagłówek HTTP `Date` zwracany przez `net/http` jest w formacie IMF-fixdate (RFC 9110 / podzbiór RFC 2822 z `GMT`).

### 1.2 Tworzenie wiadomości (`POST /2010-04-01/Accounts/{AccountSid}/Messages.json`)

- **Kod odpowiedzi przy sukcesie:** `201 Created` z obiektem JSON zasobu Message [T1].
- **Parametry formularza (`application/x-www-form-urlencoded`):**

| Parametr | Typ | Wymagany | Opis wg dokumentacji Twilio [T1, T4] | Mapowanie w tikkerze (propozycja dla C01) |
|---|---|---|---|---|
| `To` | string | tak | Numer odbiorcy w formacie E.164 (np. `+15558675310`) lub adres kanału (`whatsapp:…`) | `peer` (normalizacja E.164 przez `internal/sms`; adresy `whatsapp:` odrzucane błędem `21211`) |
| `From` | string | warunkowo (bez `MessagingServiceSid`) | Numer nadawcy E.164, short code lub Alphanumeric Sender ID | Wybór kanału tikkera (C10: mapowanie `From` → kanał; szczegóły w ADR 0006) |
| `Body` | string | warunkowo (gdy brak `MediaUrl`/`ContentSid`) | Treść SMS, w Twilio do 1600 znaków | `body` (walidacja segmentów/kodowania wg kanału i `internal/sms.Plan`) |
| `StatusCallback` | string (URI) | nie | URL, na który Twilio wyśle `POST` ze zmianami statusu wiadomości | Zapis do tabeli `compat_callbacks` (C03, C11) z walidacją SSRF |
| `ValidityPeriod` | integer | nie | Maksymalny czas przebywania w kolejce w sekundach (`1`–`36000`, domyślnie `36000`) [T4] | Mapowanie na `expires_at = now + ValidityPeriod` |
| `MessagingServiceSid` | string (`MG…`) | nie | 34-znakowy identyfikator Messaging Service (alternatywa dla `From`) [T1] | **Poza zakresem** (PLAN §7.1 pkt 5) — odrzucić czytelnym błędem Twilio |
| `MediaUrl` | string (URI) | nie | Załącznik MMS [T4] | **Poza zakresem** (brak MMS) |
| `ContentSid` | string (`HX…`) | nie | Szablon Content API [T4] | Poza zakresem |
| `MaxPrice` | number | nie | Oznaczony w dokumentacji jako **[OBSOLETE]** (brak efektu) [T4] | Ignorować |
| `ProvideFeedback` | boolean | nie | Domyślnie `false` (subzasób Feedback) [T4] | Ignorować |
| `Attempt` | integer | nie | Licznik prób dostarczenia po stronie klienta [T4] | Ignorować |

Uwaga: Twilio dokumentuje kod **`20001`** jako **ostrzeżenie** (*warning*) dla nieznanych/zignorowanych parametrów (nie błąd HTTP `400`) [T6]. W C01/C13 należy rozstrzygnąć, czy tikker ignoruje nieznane parametry (zgodność z SDK wysyłającymi dodatkowe pola opcjonalne), czy je odrzuca (`[WERYFIKACJA: W-TW-03]`).

### 1.3 Format odpowiedzi — zasób Message

Pełny zbiór właściwości obiektu Message zwracanego przez `POST .../Messages.json`, `GET .../Messages/{Sid}.json` oraz elementy tablicy `messages[]` w `GET .../Messages.json` [T1, T2, T5]:

| Pole | Typ JSON | Nullable | Opis wg dokumentacji Twilio | Uwagi dla tikkera |
|---|---|---|---|---|
| `sid` | string | nie | 34 znaki: `SM` + 32 znaki (hex) dla SMS (`MM` dla MMS) | `SM` + ULID wiadomości w hex (PLAN §7.1 pkt 1) |
| `account_sid` | string | nie | 34 znaki: `AC` + 32 znaki hex | Deterministyczny `AC` + hex z ID tokenu |
| `api_version` | string | nie | Zawsze `"2010-04-01"` | Stała `"2010-04-01"` |
| `body` | string | nie | Treść wiadomości (po retencji może być pusta) | `Message.Body` |
| `date_created` | string | nie | RFC 2822 w GMT (`+0000`) | `Message.CreatedAt` |
| `date_sent` | string | **tak** | RFC 2822 w GMT; `null` gdy `queued` lub błąd przed wysyłką | `Message.SentAt` (dla `in`: `ReceivedAt` lub `CreatedAt`) |
| `date_updated` | string | nie | RFC 2822 w GMT (ostatnia zmiana stanu) | Ostatni znany znacznik (`SentAt`/`ReceivedAt`/`CreatedAt`) |
| `direction` | string | nie | `inbound`, `outbound-api`, `outbound-call`, `outbound-reply` | `out` → `"outbound-api"`, `in` → `"inbound"` |
| `error_code` | integer | **tak** | Kod błędu Twilio przy `failed`/`undelivered`, inaczej `null` | `null` albo zmapowany kod Twilio (np. `30008`) |
| `error_message` | string | **tak** | Opis błędu lub `null` | `null` albo `Message.LastError` (bez danych wrażliwych) |
| `from` | string | nie | Numer/identyfikator nadawcy | Dla `out`: numer/etykieta kanału; dla `in`: `Message.Peer` |
| `messaging_service_sid` | string | **tak** | SID usługi `MG…` lub `null` | Zawsze `null` |
| `num_media` | **string** | nie | Liczba załączników jako napis, np. `"0"` [T5] | Zawsze `"0"` (uwaga: **string**, nie int!) |
| `num_segments` | **string** | nie | Liczba segmentów SMS jako napis, np. `"1"` [T5] | `strconv.Itoa(Message.Segments)` (**string**, nie int!) |
| `price` | string | **tak** | Koszt wiadomości jako napis dziesiętny (ujemny przy obciążeniu) lub `null` przed rozliczeniem [T1, T5] | `null` (własna karta SIM) |
| `price_unit` | string | **tak** | Kod waluty ISO 4217 (np. `"USD"`) albo **`null`** — oficjalny przykład zasobu `queued` w dokumentacji Twilio ma jednocześnie `"price": null` oraz `"price_unit": null` [T1, T5] | `null` (spójne z nierozliczonym SMS-em i oficjalnym przykładem `queued`) albo ustalony kod waluty w ADR 0006 |
| `status` | string | nie | Status cyklu życia wiadomości (patrz niżej) | Mapowanie z `domain.MessageStatus` |
| `subresource_uris` | object | nie | Mapa URI podzasobów, m.in. `{"media": "/2010-04-01/Accounts/{AC}/Messages/{SM}/Media.json"}` [T2, T5] | Obiekt z kluczem `"media"` (względem aktywnego prefiksu) |
| `to` | string | nie | Numer odbiorcy (E.164) | Dla `out`: `Message.Peer`; dla `in`: numer/etykieta kanału |
| `uri` | string | nie | Względny URI zasobu, np. `"/2010-04-01/Accounts/{AC}/Messages/{SM}.json"` [T5] | Ścieżka zasobu z uwzględnieniem prefiksu żądania |

**Statusy wiadomości w Twilio [T1, T7]:**
- Wychodzące: `accepted` (tylko Messaging Services), `scheduled`, `canceled` (w Twilio dotyczy anulowanej wiadomości zaplanowanej), `queued`, `sending`, `sent`, `delivered`, `undelivered`, `failed`, `partially_delivered` *(deprecated)*.
- Przychodzące: `receiving`, `received`.
- Kanały RCS/WhatsApp: `read`.

**Naturalne mapowanie statusów tikker → Twilio (wejście do C01):**
- `queued` → `queued`
- `sending` → `sending`
- `sent` → `sent` (status `delivered` poza zakresem wg PLAN §7.1 pkt 5)
- `failed` → `failed`
- `cancelled` → `canceled` (uwaga na amerykańską pisownię z jednym `l` w Twilio!)
- `received` → `received`

### 1.4 Odczyt, usuwanie i filtry listy (`GET`/`DELETE`)

- **Pojedyncza wiadomość:** `GET /2010-04-01/Accounts/{AccountSid}/Messages/{MessageSid}.json` → `200 OK` + zasób Message (lub `404` z kodem `20404`) [T6].
- **Usuwanie:** `DELETE /2010-04-01/Accounts/{AccountSid}/Messages/{MessageSid}.json` → `204 No Content` (puste ciało) [T8].
  - W prawdziwym Twilio `DELETE` trwale usuwa ukończony rekord wiadomości, a próba usunięcia wiadomości będącej jeszcze w przetwarzaniu zwraca błąd **`20009`** (*„Cannot delete this resource before it is complete”*) [T8]. Anulowanie zaplanowanej wiadomości w Twilio odbywa się przez `POST .../Messages/{Sid}.json` z `Status=canceled`.
  - **Świadome odstępstwo w tikkerze (PLAN C10):** `DELETE .../Messages/{Sid}.json` anuluje wiadomość w kolejce (`queued` → `cancelled`), analogicznie do `DELETE /api/v1/messages/{id}`. Zachowanie dla wiadomości już ukończonych/wysłanych (`409`/`400` z kodem `20009` lub podobnym) jest lokalną decyzją projektową do utrwalenia w ADR 0006 (C01) (`[WERYFIKACJA: W-TW-04]`).
- **Lista i filtry (`GET /2010-04-01/Accounts/{AccountSid}/Messages.json`) [T1, T8, T16, T17]:**
  - `To` — filtr po numerze odbiorcy (E.164).
  - `From` — filtr po numerze nadawcy.
  - `DateSent` — filtr daty (dokładny `DateSent=YYYY-MM-DD`) oraz filtry zakresowe o **nazwach kluczy zapytań `DateSent<` i `DateSent>`**, po których w query stringu następuje standardowy separator klucz–wartość `=`: na sieci daje to `DateSent<=<wartość>` (URL-encoded `DateSent%3C=...`) dla `date_sent_before` oraz `DateSent>=<wartość>` (URL-encoded `DateSent%3E=...`) dla `date_sent_after` [T1, T16, T17]. Zarówno `twilio-python`, jak i `twilio-node` używają dokładnie kluczy `DateSent<` i `DateSent>` (z `=` jako separatorem query); parser tikkera w C10 musi zachowywać te dokładne nazwy kluczy bez mylenia ich z operatorami porównania.
  - `[WERYFIKACJA: W-TW-05]` W C13 należy przetestować pełne znaczniki daty i czasu (`YYYY-MM-DDTHH:MM:SSZ`) generowane przez `twilio-python` / `twilio-node` dla `DateSent<` i `DateSent>` oraz — jeśli semantyka brzegowa dla date-time jest kontraktowa — zweryfikować ją przeciw realnym odpowiedziom Twilio.

### 1.5 Stronicowanie (Pagination)

Zasób listy `GET .../Messages.json` używa modelu stronicowania Twilio z metadanymi i linkami względnymi [T1, T9]:

- **Parametry zapytania:**
  - `PageSize` (integer) — liczba rekordów na stronie; domyślnie `50`, maksimum `1000` [T1, T9].
  - `Page` (integer, 0-indeksowane) — **stan po stronie klienta** (indeks bieżącej strony przekazywany z powrotem w linkach, nie niezależny selektor arbitralnego offsetu) [T1, T9].
  - `PageToken` (string) — nieprzezroczysty token kursora **dostarczany przez API** i osadzany w `next_page_uri` / `previous_page_uri` [T1, T9]. Klienci i SDK nawigują, podążając za zwróconymi linkami `next_page_uri` / `previous_page_uri`, które zachowują aktywne filtry (`To`, `From`, `DateSent`, `DateSent<`, `DateSent>`) — model ten dobrze pasuje do kursorowej paginacji tikkera.
- **Pola odpowiedzi listy JSON [T9]:**
  - `messages`: tablica obiektów Message.
  - `uri`: względny URI bieżącej strony (z parametrami zapytania).
  - `first_page_uri`: względny URI pierwszej strony (`Page=0`).
  - `previous_page_uri`: względny URI poprzedniej strony albo `null` na pierwszej stronie.
  - `next_page_uri`: względny URI następnej strony (z `PageToken` i zachowanymi filtrami) albo `null` na ostatniej stronie.
  - `page`: integer, numer bieżącej strony (od `0`).
  - `page_size`: integer, żądany/efektywny rozmiar strony.
  - `start`: integer, 0-indeksowany indeks pierwszego elementu na stronie (dla pustej strony `[WERYFIKACJA: W-TW-06]` — dokładne wartości `start`/`end` przy `messages: []`).
  - `end`: integer, 0-indeksowany indeks ostatniego elementu na stronie.

### 1.6 Format i kody błędów Twilio

Błędy REST API Twilio zwracają JSON (nie RFC 9457 `application/problem+json` jak `/api/v1`; ogólna dokumentacja Twilio opisuje także wariant XML dla żądań bez `.json`) [T18]. W ogólnym envelope wyjątku JSON Twilio **wymagane są wyłącznie pola `status` i `message`**, natomiast **`code` oraz `more_info` są opcjonalne** [T18]. W odpowiedziach tikkera (i syntetycznych fiksturach błędów) uzasadnione jest zwracanie wszystkich czterech pól zawsze wtedy, gdy istnieje konkretny kod błędu Twilio:

```json
{
  "code": 21211,
  "message": "The 'To' phone number is not a valid phone number.",
  "more_info": "https://www.twilio.com/docs/errors/21211",
  "status": 400
}
```

- `status` (integer, **wymagane**): kod statusu HTTP (zgodny ze statusem odpowiedzi HTTP) [T18].
- `message` (string, **wymagane**): czytelny opis błędu [T18].
- `code` (integer, *opcjonalne w ogólnym envelope Twilio*): wewnętrzny kod błędu Twilio [T18].
- `more_info` (string, *opcjonalne w ogólnym envelope Twilio*): URL do dokumentacji błędu (np. `https://www.twilio.com/docs/errors/<code>`) [T18].

**Katalog istotnych kodów błędów i ostrzeżeń Twilio [T6, T8, T10]:**

| Kod | HTTP | Nazwa / znaczenie w Twilio | Kontekst w tikkerze |
|---|---|---|---|
| `11200` | — (webhook) | HTTP retrieval failure (błąd/timeout żądania webhooka) | Logowanie/diagnostyka błędów `StatusCallback` |
| `12100` | 500 (webhook) | Document parse failure (błędny XML TwiML w odpowiedzi webhooka) | Poza zakresem tikkera (brak parsowania TwiML wg PLAN §7.1 pkt 5) |
| `17581` / `17585` | — (webhook) | Status callback timed out / redirect limit exceeded | Diagnostyka `StatusCallback` |
| `20001` | — *(warning)* | Unknown / ignored parameters (ostrzeżenie o zignorowanych parametrach, **nie** błąd HTTP 400) [T6] | Decyzja w C01/C13: ignorować nieznane parametry vs odrzucać (W-TW-03) |
| `20003` | 401 | Authenticate / Permission Denied | Brak/zły token, niezgodny `AccountSid` w ścieżce (dla 403/braku zakresu por. W-TW-07) |
| `20009` | 400/409 | Cannot delete this resource before it is complete | Próba usunięcia nieukończonego zasobu (patrz W-TW-04) |
| `20404` | 404 | The requested resource was not found | Nieznany `MessageSid` lub ścieżka |
| `20429` | 429 | Too Many Requests (w Twilio dotyczy m.in. limitów współbieżności i wybranych limitów szybkości) [T6] | Mapowanie tikkera dla limitu żądań API per token (`TIKKER_API_RATE_LIMIT`) |
| `21211` | 400 | Invalid 'To' Phone Number | `invalid_phone_number` z tikkera |
| `21602` | 400 | Message body is required | Puste `Body` |
| `21603` | 400 | A 'From' or 'MessagingServiceSid' parameter is required | Brak `From` (lub nieobsługiwany `MessagingServiceSid`) |
| `21604` | 400 | The destination 'To' phone number is required | Brak `To` |
| `21606` | 400 | The 'From' phone number is not a valid, SMS-capable Twilio number | Nieznany/wyłączony kanał dla `From` |
| `21617` | 400 | The concatenated message body exceeds the 1600 character limit | Przekroczony limit długości/segmentów (`too_many_segments`) |
| `30001` | — (async) | Queue overflow | Przepełnienie kolejki (w `error_code` zasobu/callbacka) |
| `30008` | — (async) | Unknown error (carrier delivery failure) | Ogólny błąd wysyłki modemu/RouterOS (`failed`) |

`[WERYFIKACJA: W-TW-07]` Dokładny kod błędu Twilio i status HTTP zwracany przy brakującym zakresie uprawnień (`sms:send` vs `sms:read`) — `403 Forbidden` vs `401 Unauthorized` oraz czy kod `20003` występuje przy obu statusach.

### 1.7 Podpis `X-Twilio-Signature` (HMAC-SHA1)

Algorytm podpisu żądań webhookowych (`StatusCallback` i webhook przychodzący) wg oficjalnej dokumentacji bezpieczeństwa Twilio oraz walidatorów SDK (`twilio-python` `request_validator.py`, `twilio-php` `RequestValidatorTest.php`) [T11, T12, T19]:

1. Weź **pełny URL** żądania (schemat TLS `https` lub `http`, host, port, ścieżka oraz pełny query string **w dokładnie podanej kolejności** — query string **nie** jest sortowany przy budowie podpisu) [T11, T12]:
   - **Jawne porty są zachowywane** dla callbacków SMS (porty domyślne `:443` dla HTTPS i `:80` dla HTTP nie są dopisywane, jeśli nie występowały jawnie w URL) [T11].
   - **Część `userinfo` (`user:pass@`) jest wykluczana** z podpisywanego URL dla callbacków SMS [T11].
   - `[WERYFIKACJA: W-TW-08]` Ewentualne różnice normalizacji URI / kodowania procentowego między poszczególnymi SDK (`twilio-python`, `twilio-node`, `twilio-php`) warto sprawdzić w testach krzyżowych `RequestValidator` w C11/C13.
2. Dla żądania `POST` z `Content-Type: application/x-www-form-urlencoded`:
   - Wyodrębnij wszystkie parametry formularza (zdekodowane klucze i wartości).
   - Posortuj klucze **leksykograficznie** w porządku kodów znaków ASCII/UTF-8 (wielkie litery przed małymi, np. `AccountSid`, `Body`, `From`, `MessageSid`, …) [T11].
   - Dla każdego klucza **posortuj i zdeduplikuj** powtarzające się wartości tego samego klucza (potwierdzone w `twilio-python` `request_validator.py` oraz teście duplikatów w `twilio-php` `RequestValidatorTest.php`) [T12, T19], a następnie doklej do łańcucha kolejno `klucz` + `wartość` **bez żadnych separatorów** (`=`, `&`).
   - Dla `POST` z `application/json` (poza zakresem SMS Twilio, ale warto odnotować): do URL dopisuje się parametr query `bodySHA256=<hex sha256 raw body>` i nie dokleja się ciała [T11].
3. Oblicz `HMAC-SHA1(klucz = AuthToken / sekret podpisu, dane = złożony łańcuch UTF-8)` [T11].
4. Zakoduj wynik binarny (20 bajtów) w standardowym **Base64** i umieść w nagłówku `X-Twilio-Signature` [T11].

**Oficjalny wektor testowy (`twilio-php` `RequestValidatorTest.php`, zweryfikowany obliczeniowo):**
- Sekret: `12345`
- URL: `https://mycompany.com/myapp.php?foo=1&bar=2` *(uwaga: publiczny poradnik bezpieczeństwa Twilio [T11] w analogicznym przykładzie używa domeny `example.com` i daje inny skrót; poniższy wektor odpowiada dosłownie testowi jednostkowemu `twilio-php` [T12])*
- Parametry POST: `CallSid=CA1234567890ABCDE`, `Caller=+14158675309`, `Digits=1234`, `From=+14158675309`, `To=+18005551212`
- Złożony ciąg: `https://mycompany.com/myapp.php?foo=1&bar=2CallSidCA1234567890ABCDECaller+14158675309Digits1234From+14158675309To+18005551212`
- Oczekiwany nagłówek `X-Twilio-Signature`: `RSOYDt4T1cUTdK1PDd93/VVr8B8=` (zapisany w [`testdata/compat/twilio/signature_official_vector.json`](../../testdata/compat/twilio/signature_official_vector.json)).

Uwaga dla tikkera (PLAN §7.1 pkt 2): ponieważ tikker przechowuje tylko hash SHA-256 tokenu API, podpis `X-Twilio-Signature` korzysta z osobnego, szyfrowanego sekretu podpisu (przechowywanego przez `internal/secrets`), który użytkownik przepisuje do walidatora po swojej stronie.

### 1.8 Webhook przychodzący (Incoming SMS)

Gdy nadchodzi SMS, Twilio wysyła żądanie HTTP z nagłówkiem `X-Twilio-Signature` [T13, T20]:
- **Transport (nie mieszać `GET` i `POST`!):**
  - Dla **`POST`**: parametry są przesyłane w ciele żądania jako `application/x-www-form-urlencoded` [T13, T20].
  - Dla **`GET`**: parametry są przesyłane w **query stringu URL** (nie w ciele formularza) [T13, T20].
- **Bazowe parametry webhooka przychodzącego wg referencji Twilio [T13]:**
  - Aliasy SID: `MessageSid` (`SM…`), `SmsSid` (wartość identyczna), `SmsMessageSid` (wartość identyczna), `AccountSid` (`AC…`) (oraz `MessagingServiceSid`, gdy ma zastosowanie — poza zakresem tikkera).
  - Pola podstawowe: `From` (E.164), `To` (kanał tikkera), `Body` (treść SMS), `NumMedia` (`"0"` dla SMS bez załączników), `NumSegments` (liczba segmentów jako string, np. `"1"`).
  - Indeksowane pola multimediów (obecne tylko przy MMS, gdy `NumMedia > 0` — poza zakresem tikkera): `MediaUrlN`, `MediaContentTypeN` (`N = 0..NumMedia-1`) [T13].
  - Opcjonalne pola geolokalizacyjne: `FromCity`, `FromState`, `FromZip`, `FromCountry`, `ToCity`, `ToState`, `ToZip`, `ToCountry` (puste lub pomijane, gdy operator ich nie dostarcza) [T13].
  - **Ważne zastrzeżenie:** oficjalna referencja webhooka przychodzącego [T13] **nie wymienia `MessageStatus`, `SmsStatus` ani `ApiVersion`** jako bazowych parametrów żądania przychodzącego (ewentualne dodatkowe pola opcjonalne z realnych dostarczeń — `[WERYFIKACJA: W-TW-09]`).
- **Odpowiedź i ponowienia w Twilio:** Twilio oczekuje odpowiedzi HTTP `200 OK` z dokumentem TwiML (`<Response/>` lub instrukcją odpowiedzi) i obsługuje konfigurację *Webhook Connection Overrides* (domyślnie `1` ponowienie przy błędzie połączenia, por. §1.9) oraz Fallback URL [T13, T15, T20].
- **Zachowanie w tikkerze (C12, PLAN §7.1 pkt 5):** tikker wysyła webhook `format: twilio` metodą `POST` (`application/x-www-form-urlencoded`) z bazowymi parametrami przychodzącymi i podpisem `X-Twilio-Signature`, **nie parsuje TwiML** (brak auto-odpowiedzi) i stosuje własną politykę kolejki webhooków z ponowieniami (`internal/webhook`, por. [webhooks.md](../webhooks.md)).

### 1.9 Zachowanie `StatusCallback`

- **Żądanie:** `POST` z `Content-Type: application/x-www-form-urlencoded` i podpisem `X-Twilio-Signature` [T14].
- **Parametry formularza [T14, T21]:**
  - `MessageSid`, `SmsSid` — SID wiadomości (`SM…`).
  - `MessageStatus` (oraz `SmsStatus` w publikowanych przykładach callbacków) — bieżący status (`queued`, `sending`, `sent`, `failed`; `delivered`/`undelivered` poza zakresem tikkera).
  - `AccountSid`, `From`, `To`, `ApiVersion` (`"2010-04-01"`).
  - `ErrorCode` — warunkowo obecny, gdy status to `failed` (lub `undelivered`); na statusach pomyślnych pomijany [T14, T21].
  - `[WERYFIKACJA: W-TW-09]` Opcjonalne / dodatkowe pola webhooków: czy `StatusCallback` przekazuje `ErrorMessage` obok `ErrorCode` oraz jakie dodatkowe klucze ponad zestaw bazowy (np. `SmsStatus`/`ApiVersion` na przychodzących) pojawiają się w realnych żądaniach Twilio.
- **Zalecana odpowiedź HTTP:** poradnik `StatusCallback` Twilio [T14] zaleca odpowiedź **`HTTP 200` bez ciała odpowiedzi** (*empty response body*). Akceptowanie dowolnego kodu **`2xx`** (w tym `204 No Content`) jako sukcesu jest **polityką tikkera**, a nie potwierdzoną uniwersalną gwarancją wszystkich mechanizmów Twilio.
- **Timeout, przekierowania i ponowienia w Twilio:** domyślny timeout połączenia/odczytu oraz polityka ponowień są opisane w dokumentacji *Webhook Connection Overrides* [T15]: Twilio dokumentuje łączny timeout do **15 s**, podążanie za przekierowaniami `3xx` do limitu (ostrzeżenie `17585`) oraz **domyślną liczbę ponowień równą `1`** w polityce **błędu połączenia** (*connect failure*) [T15].
- **Polityka tikkera (PLAN C11):** tikker **nie** śledzi przekierowań i blokuje adresy prywatne/loopback (polityka SSRF z [webhooks.md](../webhooks.md)), traktuje `2xx` jako sukces oraz realizuje własną gwarancję **at-least-once z trwałą dzierżawą i wykładniczym backoffem** (wzorzec `internal/webhook` / `mail_outbox`), ponawiając błędy połączenia, timeouty oraz `5xx`/`408`/`429`.

---

## 2. SMSEagle API (v2 i v1)

SMSEagle udostępnia dwie generacje API: **API v2** (REST/JSON, dostępne od firmware SMSEagle v5.0+) oraz starsze **API v1** składające się z **HTTP API** (`/http_api/*`) i **JSON-RPC API** (`/jsonrpc/*`) [S1, S5, S8].

> **Stan potwierdzenia ścieżek API v2 (wpływ na C01 i C20):**
> W [PLAN §7](../PLAN.md#7-warstwy-zgodności-api-twilio-smseagle-smtpsms) warstwa SMSEagle v2 jest określona ogólnie jako `/api/v2/messages/*`. Niezależne źródła producenta (oficjalny szablon Zabbix `media_smseagle.yaml` [S3] i poradnik integracji n8n [S4]) **potwierdzają endpoint wysyłki `POST /api/v2/messages/sms`** (JSON z tablicą `to`, polem `text` oraz nagłówkiem `access-token`). Notatki wydań firmware [S5] i ogłoszenie na portalu wsparcia SMSEagle [S6] potwierdzają wprowadzenie API v2 w v5.0 oraz uproszczonego endpointu **`POST /api/v2/messages/sms_single_post`** w v6.01 (jego dokładny schemat pozostaje `[WERYFIKACJA: W-SE-01, W-SE-03]`). Zgłoszenie klienta na portalu wsparcia producenta [S7] dokumentuje ponadto obserwację `GET /api/v2/messages/inbox?id_from=…` oraz statusu `404` z polem `detail` przy braku pasujących wiadomości — jest to dowód dla tej konkretnej ścieżki i filtru na jednej instalacji, bez podstaw do uogólniania na pozostałe foldery, wersje firmware ani kody błędów. Strona `smseagle.eu/api/` [S1] jest wyłącznie indeksem, a interaktywna referencja `/docs/apiv2/` [S2] nie udostępniła surowego pliku OpenAPI — pełny zestaw ścieżek statusu/folderów oraz schematy odpowiedzi i błędów API v2 wymagają zrzutu OpenAPI z docelowego firmware przed zamknięciem C01 (`[WERYFIKACJA: W-SE-01, W-SE-03, W-SE-05, W-SE-06]`).

### 2.1 SMSEagle API v2 (REST / JSON)

#### Uwierzytelnianie

- **Potwierdzone mechanizmy:**
  1. **Nagłówek HTTP `access-token: <token>`** — udokumentowany i używany w oficjalnych integracjach SMSEagle (szablon Zabbix `media_smseagle.yaml` [S3], poradnik n8n [S4]).
  2. **Token w ciele żądania pod kluczem `access-token`** — potwierdzony w notatkach wydania firmware 5.02 [S5].
- **Niepotwierdzone (`[WERYFIKACJA: W-SE-02]`):** obsługa tokenu w query stringu i jego dokładna pisownia (`access-token`, `access_token`, `_access_token`), alternatywne nazwy klucza w JSON (`access_token`), obsługa nagłówka `Authorization: Bearer <token>` oraz priorytet między transportami.

#### Wysyłka SMS (`POST /api/v2/messages/sms`)

- **Potwierdzone nagłówki i metoda:** `POST /api/v2/messages/sms`, `Content-Type: application/json`, `access-token: <token>` [S3, S4].
- **Pola żądania JSON (oddzielenie faktów ze źródeł producenta od `[WERYFIKACJA]`):**

| Pole | Typ JSON | Status potwierdzenia | Opis wg zweryfikowanych źródeł / stan `[WERYFIKACJA]` | Uwagi dla tikkera |
|---|---|---|---|---|
| `to` | `string[]` | **Potwierdzone** [S3, S4] | Tablica numerów odbiorców, np. `["+48500100200"]` | Każdy element → osobna wiadomość tikkera |
| `text` | `string` | **Potwierdzone** [S3, S4] | Treść SMS | `body` |
| `priority` | `integer` | **Potwierdzone** [S3] | Liczbowy priorytet w szablonie Zabbix (`integer`); obsługa ewentualnego aliasu `highpriority` w v2 jest **niepotwierdzona** (`[WERYFIKACJA: W-SE-13]`) | Akceptować opcjonalnie (kolejka FIFO w tikkerze) |
| `date` | `string` | **Częściowo potwierdzone** [S3] | Szablon Zabbix używa konwencji **`YYYYmmDDHHMM`** (nie potwierdzono ISO 8601 ani wyłączności jednego formatu — `[WERYFIKACJA: W-SE-13]`) | Poza zakresem lub odrzucić w C01 |
| `modem_no` | `string` *(w szablonie)* / `[WERYFIKACJA]` | **Częściowo potwierdzone** [S3] | Szablon Zabbix przekazuje niestandardową wartość `modem_no` bezpośrednio jako **string** z parametru szablonu (bez rzutowania na integer); akceptowane typy wire (string vs integer vs oba) wymagają weryfikacji (`[WERYFIKACJA: W-SE-13]`) | Mapowanie `modem_no` → kanał tikkera (C20); akceptacja int i string jako opcja w ADR 0006 |
| `test` | `boolean` | **Potwierdzone na wejściu** [S3] | Flaga logiczna (`true`/`false`) trybu symulacji w szablonie Zabbix. Zwracanie `id: 0` jest udokumentowane dla **v1** (`/apiv1/` [S8]); kształt odpowiedzi v2 przy `test: true` jest niepotwierdzony (`[WERYFIKACJA: W-SE-13]`) | Do decyzji w ADR 0006 |
| `contacts` / `groups`, `encoding`, `validity`, `flash`, `oid` | `[WERYFIKACJA]` | **Niepotwierdzone wire** (`[WERYFIKACJA: W-SE-13]`) | Opcjonalne pola wymagające potwierdzenia nazw, typów wire i wartości domyślnych w pliku OpenAPI docelowego firmware | Mapowanie (`oid` → `client_ref`, `validity` → `expires_at`, `encoding` → tryb kodowania) po potwierdzeniu w C01 |

- **Wariant `POST /api/v2/messages/sms_single_post` (od firmware 6.01):** nazwa i istnienie endpointu prostego `POST` są potwierdzone w notatkach wydań [S5] i ogłoszeniu producenta [S6]; dokładny schemat żądania i odpowiedzi wymaga potwierdzenia (`[WERYFIKACJA: W-SE-01, W-SE-03]`).
- **Kod HTTP i format odpowiedzi JSON (`[WERYFIKACJA: W-SE-03]` — SYNTHETIC):**
  - Oficjalny szablon Zabbix [S3] akceptuje **dowolny status `2xx`** i **nie polega** na konkretnych polach JSON odpowiedzi (`status`/`message`/`number`/`id`).
  - Brak publicznego dowodu wire potwierdzającego, że `POST /api/v2/messages/sms` zawsze zwraca `200 OK` z tablicą `[{"status":"queued","message":"OK","number":...,"id":...}]`. Fikstura `testdata/compat/smseagle/v2_send_sms_response.json` jest **syntetyczną propozycją** (`SYNTHETIC`) wymagającą weryfikacji przeciw plikowi OpenAPI urządzenia lub przechwyconym odpowiedziom przed zablokowaniem kontraktu C01 (`[WERYFIKACJA: W-SE-03]`).

#### Odczyt wiadomości i statusu (`GET /api/v2/messages/…`) — `[WERYFIKACJA: W-SE-01, W-SE-04, W-SE-05]`

- **Jedna obserwacja z portalu wsparcia producenta:** zgłoszenie klienta [S7] obserwuje ścieżkę **`GET /api/v2/messages/inbox?id_from=…`** zwracającą `404` z polem `detail`, gdy żaden rekord nie pasuje do `id_from`.
- **Elementy niepotwierdzone (nie wolno ich traktować jako potwierdzonego kontraktu bez OpenAPI/zrzutów z docelowego firmware):**
  - Pełny wykaz nazw folderów (np. czy wszystkie `inbox`, `outbox`, `sent`, `error`, `delivered` występują pod `/api/v2/messages/{folder}` vs `/api/v2/messages/sms/{folder}`) oraz dokładna ścieżka pobrania statusu pojedynczej wiadomości (`/api/v2/messages/status/{id}` vs `/api/v2/messages/sms/{id}`) (`[WERYFIKACJA: W-SE-01]`).
  - Pełny zestaw parametrów filtrowania i stronicowania (`id_to`, `limit`, `offset`, `number`, `date_from`, `date_to`, `unread`, `modem_no`, semantyka granic `id_from`/`id_to` oraz zachowanie dla pustej skrzynki) (`[WERYFIKACJA: W-SE-04]`).
  - Schemat JSON pojedynczego rekordu (nazwy pól, wielkość liter `ID` vs `id`, typy `id_folder`, format dat, pola `sent`/`outbox`/`error`): fikstura `testdata/compat/smseagle/v2_inbox_response.json` wywiedziona ze schematu bazy Gammu/PostgreSQL jest **SYNTHETIC** i niepotwierdzona zrzutem wire v2 (`[WERYFIKACJA: W-SE-05]`).

#### Kody HTTP i format błędów w API v2 — `[WERYFIKACJA: W-SE-06]`

- Potwierdzone źródłowo są wyłącznie: akceptacja dowolnego `2xx` w szablonie Zabbix [S3] oraz obserwacja `404` z kluczem `detail` w zgłoszeniu klienta dla pustego `GET /api/v2/messages/inbox?id_from=…` [S7] (bez podstaw do uogólnienia na inne ścieżki, kody i wersje).
- Dokładne kody statusu (`400`, `401`, `403`, `404`, `422`, `5xx`) oraz jednolity schemat JSON odpowiedzi błędu (`detail` vs `message` vs `status`/`code`/`message`) wymagają weryfikacji w OpenAPI docelowego firmware (`[WERYFIKACJA: W-SE-06]`). Fikstury `v2_error_400.json` i `v2_error_401.json` są **SYNTHETIC**.

### 2.2 SMSEagle API v1 — HTTP API (`/http_api/*`)

Starsze API wykorzystywane w skryptach Nagios, PRTG, Icinga i integracjach legacy [S8, S9].

#### Wysyłka (`GET /http_api/send_sms` oraz alias `/index.php/http_api/send_sms`)

- **Metoda HTTP:** oficjalna referencja `/apiv1/` [S8] dokumentuje metodę **`GET`** (parametry w query stringu), a przykłady kodu producenta [S9] pokazują także ścieżkę z prefiksem `/index.php/http_api/send_sms`.
  - Obsługa formularzowego **`POST`** (`application/x-www-form-urlencoded`) na `/http_api/send_sms` i `/http_api/read_sms` **nie jest potwierdzona** w oficjalnej referencji `/apiv1/` — traktować jako otwarte pytanie sprzętowe albo świadomą decyzję zgodnościową tikkera w C01/C21 (`[WERYFIKACJA: W-SE-14]`, por. PLAN C21).
- **Uwierzytelnianie:**
  - `access_token` (zalecane w v1) **albo** para `login` + `pass` [S8].
  - **Bezpieczeństwo (PLAN §7.1 pkt 4):** przesyłanie poświadczeń w query stringu `GET` wymaga w tikkerze jawnej flagi konfiguracyjnej `allow_query_credentials` oraz redakcji parametrów `access_token`, `pass`, `login` w logach HTTP i audycie.
- **Parametry [S8]:**
  - `to` (wymagany): numer odbiorcy lub wiele numerów rozdzielonych przecinkami.
  - `message` (wymagany): treść wiadomości (URL-encoded).
  - `unicode` (`0` domyślnie, `1` = Unicode/UCS-2).
  - `flash` (`0` domyślnie, `1` = Flash SMS).
  - `modem_no` (numer modemu).
  - `highpriority` (`0` normalny, `1`–`9` wyższy priorytet).
  - `date` (`YYYYmmDDHHMM` — planowanie wysyłki).
  - `oid` (varchar 36 — identyfikator użytkownika).
  - `validity` (`1h`, `1d`, `max` itd.).
  - `test` (`1` = tryb symulacji; w v1 `/apiv1/` dokumentuje zwracanie `ID=0` [S8]).
  - `responsetype`: oficjalna referencja HTTP API v1 [S8] wymienia wyłącznie **`text`** (domyślny) oraz **`xml`**. Wartości `simple` i `extended` należą do transportu **JSON-RPC** (§2.3), a nie HTTP API!
    - Dosłowna wartość `responsetype=json` (wspomniana w PLAN C21) **nie ma udokumentowanego wsparcia** w oficjalnej referencji HTTP API v1 — wymaga dowodu ze sprzętu albo jawnego oznaczenia w ADR 0006 jako rozszerzenie tikkera (`[WERYFIKACJA: W-SE-07]`).
- **Formaty odpowiedzi `send_sms` [S8]:**
  - `responsetype=text` (domyślny; status HTTP przy błędach logicznych/auth do potwierdzenia — `[WERYFIKACJA: W-SE-08]`):
    - Sukces: `OK; ID=297` (dokładny układ przy wielu numerach w `to` — `[WERYFIKACJA: W-SE-09]`).
    - Błąd: tekst komunikatu, np. `Invalid login or password`, `Invalid access token`, `Wrong parameters` [S8].
  - `responsetype=xml`:
    - Sukces: `<xml><message_id>297</message_id><status>ok</status></xml>` [S8].
    - Błąd: `<xml><error_text>Invalid access token</error_text><status>error</status></xml>` [S8].

#### Odczyt (`GET /http_api/read_sms`)

- **Metoda HTTP:** dokumentowana jako **`GET`** [S8] (formularzowy `POST` — `[WERYFIKACJA: W-SE-14]`).
- **Parametry [S8]:** `access_token` (lub `login`+`pass`), `folder` (wymagany: `inbox`, `sentitems`, `outbox`, `sendingerror`), `idfrom`, `idto`, `from`, `to`, `datefrom`, `dateto` (`YYYYmmDDHHMMSS`), `limit`, `unread` (`1`), `responsetype` (`text`|`xml`), `createdby`, `modem_no`.
- **Formaty odpowiedzi:** oficjalna referencja `/apiv1/` [S8] publikuje przykłady odpowiedzi **`text`** oraz **`xml`** dla odczytu rekordów; przy braku wyników zwracany jest komunikat `No data to display` (w XML: `<error_text>No data to display</error_text><status>error</status>`). W zadaniu C21 wzorce odpowiedzi tekstowej i XML należy oprzeć bezpośrednio o opublikowane przykłady z `/apiv1/` [S8].

### 2.3 SMSEagle API v1 — JSON-RPC (`/jsonrpc/sms`)

- **Endpoint:** `POST /jsonrpc/sms` (oraz alias `/index.php/jsonrpc/sms`), `Content-Type: application/json` [S8, S9].
- **Struktura żądania:** `{"method": "<nazwa>", "params": { ... }}` [S8]. Przykłady w `/apiv1/` używają **nazwanych parametrów (`params` jako obiekt) z wartościami typu string** dla flag i numeru modemu (np. `"modem_no": "1"`, `"unicode": "0"`).
  - `[WERYFIKACJA: W-SE-11]` Osobno należy potwierdzić: czy urządzenie akceptuje typy liczbowe/logiczne dla `modem_no` i flag, czy wspiera pozycyjne tablice `params`, jak formatuje błędy poziomu protokołu JSON-RPC (błędny JSON / nieznana metoda), czy odsyła `"jsonrpc": "2.0"` i `"id"` po ich przekazaniu przez klienta oraz jaki status HTTP zwraca przy błędach.
- **Metoda `sms.send_sms` [S8]:**
  - Parametry w `params` (w przykładach wartości string): `access_token` (lub `login`+`pass`), `to`, `message`, `date`, `highpriority`, `unicode`, `flash`, `message_type`, `modem_no`, `responsetype` (`"simple"` domyślnie lub `"extended"`).
  - **Tryb `simple` (domyślny):**
    - Sukces: `{"result": "OK; ID=297"}`.
    - Błąd (**string** pod `result`): `{"result": "Invalid access token"}`, `{"result": "Invalid login or password"}`, `{"result": "Wrong parameters"}` [S8].
  - **Tryb `extended`:**
    - Sukces (jeden odbiorca): `{"result": {"message_id": "297", "status": "ok"}}` [S8].
    - Wielu odbiorców (**tablica** pod `result`): `{"result": [{"message_id": "297", "status": "ok"}, {"message_id": "298", "status": "ok"}]}` [S8].
    - Błąd (**obiekt** pod `result` z `error_text` i `status: "error"`): `{"result": {"error_text": "Invalid access token", "status": "error"}}` [S8].
- **Metoda `sms.read_sms` [S8, S10, S11]:**
  - Parametry w `params`: `access_token` (lub `login`+`pass`), `folder` (**`inbox`, `outbox`, `sentitems`** — w przeciwieństwie do HTTP `/http_api/read_sms`, referencja JSON-RPC **nie zawiera** folderu `sendingerror` [S8]), `idfrom`, `idto`, `from`, `to`, `datefrom`, `dateto`, `limit`, `unread`, `responsetype` (`simple` lub `extended`).
  - Referencja `/apiv1/` publikuje zarówno prosty przykład rekordu `sentitems` (`apisample_readsms_sentitems.json` [S10]), jak i wariant rozszerzony (`apisample_readsms_sentitems-ext.json` [S11]). Oficjalny przykład `sentitems` zawiera m.in. pola `UpdatedInDB`, `InsertIntoDB`, `SendingDateTime`, `DeliveryDateTime`, `Text`, `DestinationNumber`, `Coding`, `SenderID`, `Status`, `StatusError`, `TextDecoded`, `ID`, `CreatorID` oraz **tekstowe** `id_folder` (string, np. `"3"`):
    ```json
    {
      "result": [
        {
          "UpdatedInDB": "2026-12-02 12:00:03",
          "InsertIntoDB": "2026-12-02 12:00:00",
          "SendingDateTime": "2026-12-02 12:00:03",
          "DeliveryDateTime": null,
          "Text": "004E006100670069006F0073...",
          "DestinationNumber": "+48500000101",
          "Coding": "Default_No_Compression",
          "SenderID": "smseagle1",
          "Status": "SendingOKNoReport",
          "StatusError": "-1",
          "TextDecoded": "Nagios alert: Service HTTP CRITICAL",
          "ID": "456",
          "CreatorID": "smseagle1",
          "id_folder": "3"
        }
      ]
    }
    ```
    (Dla `inbox` zamiast `DestinationNumber`/`SendingDateTime` występują `SenderNumber` i `ReceivingDateTime` [S8].)

### 2.4 Webhook przychodzący SMSEagle (Callback URL / Webhooks)

W SMSEagle przekazywanie przychodzących SMS-ów realizują dwa mechanizmy [S5, S12]:
1. **Callback URL / Webhooks (formularz / query):** `HTTP GET` (query string) lub `HTTP POST` (`application/x-www-form-urlencoded` / `form-data`). Podręcznik urządzenia **NXS 6.30** [S12] dokumentuje następujące domyślne nazwy pól:
   - `sender` — numer nadawcy,
   - `timestamp` — data/czas odbioru w formacie `YYYYmmddHHiiss` (np. `20261202121000`),
   - `text` — treść SMS,
   - `msgid` — numeryczne ID wiadomości w SMSEagle,
   - **`modemno`** — numer modemu (oficjalna domyślna pisownia w podręczniku NXS 6.30 [S12], **nie** `modem_no`!),
   - `oid` — opcjonalny identyfikator korelacji,
   - `apikey` — opcjonalny klucz API (pomijany, gdy nie skonfigurowano),
   - `text_binary` i `status` — dokumentowane dodatkowo dla funkcji **Webhooks** w podręczniku NXS 6.30 [S12].
   - Uwaga: firmware SMSEagle pozwala skonfigurować własne nazwy parametrów [S5] — każdy przykład z nazwą `modem_no` odnosiłby się wyłącznie do niestandardowej konfiguracji po stronie urządzenia.
2. **Automation > Webhooks (tryb JSON):** obsługuje `POST` z ładunkiem JSON [S12], jednak dokładna struktura kluczy JSON (płaski obiekt vs zagnieżdżony z polem zdarzenia) wymaga zrzutu z urządzenia przed oparciem kontraktu na trybie JSON (`[WERYFIKACJA: W-SE-12]`).
3. **Oczekiwana odpowiedź i ponowienia:** podręcznik NXS 6.30 [S12] dokumentuje **konfigurowalny kod HTTP sukcesu z wartością domyślną `200`** (nie sztywny obowiązkowy `200` bez możliwości zmiany) oraz **ponawianie dostarczenia w skonfigurowanym interwale przez 24 godziny**.

### 2.5 Jak korzystają popularne systemy monitoringu (kontekst C23)

- **Zabbix (`smseagle/smseagle-zabbix-v2`, `media_smseagle.yaml`):** korzysta z **API v2** (`POST /api/v2/messages/sms`) z nagłówkiem `access-token`, wysyłając JSON z tablicą `to`, polem `text` (oraz opcjonalnie `priority` jako int, `date` jako `YYYYmmDDHHMM`, `modem_no` jako string z parametru szablonu, `test` jako boolean) i akceptując dowolny kod HTTP `2xx` bez parsowania pól odpowiedzi [S3]. Starsze szablony Zabbix używały `/http_api/send_sms` lub `/jsonrpc/sms`.
- **Nagios:** najczęściej wywołanie `curl` na `/http_api/send_sms` (`GET` z `access_token` lub `login`/`pass`) albo na `/api/v2/messages/sms` [S8, S9].
- **PRTG:** powiadomienia HTTP URL (`GET` z parametrami w query na `/http_api/send_sms?access_token=…&to=…&message=…`) lub skrypt na API v2 [S8, S9].

---

## 3. Wpływ na projekt tikker (wejście do ADR 0006 / C01)

1. **Kontrakt ścieżek Twilio i SMSEagle przed C01:**
   - **Twilio:** oficjalne SDK (`twilio-python`, `twilio-node`) potwierdzają ścieżki `Messages.json` i `Messages/{Sid}.json` — muszą być podstawą `api/compat/twilio.yaml`; obsługa ścieżek bez `.json` to osobna decyzja zgodnościowa ADR 0006.
   - **SMSEagle v2:** potwierdzonym endpointem wysyłki jest **`POST /api/v2/messages/sms`** (zgodny z Zabbix `media_smseagle.yaml` i n8n), a od v6.01 istnieje **`POST /api/v2/messages/sms_single_post`**. Przed zamknięciem `api/compat/smseagle-v2.yaml` (C01/C20) należy ustalić docelowy model/wersję firmware SMSEagle i zebrać OpenAPI lub zanonimizowane zrzuty odpowiedzi dla ścieżek folderów/statusu, formatów pól i błędów (`W-SE-01`, `W-SE-03`, `W-SE-05`, `W-SE-06`, `W-SE-13`).
   - **SMSEagle v1 (PLAN C21):** ponieważ `/apiv1/` dokumentuje wyłącznie `GET` oraz `responsetype=text|xml` dla `/http_api/*`, w ADR 0006 należy jawnie zdecydować, czy formularzowe `POST` (`W-SE-14`) i `responsetype=json` (`W-SE-07`) mają być wspierane jako potwierdzone na sprzęcie, czy jako rozszerzenia zgodnościowe tikkera.
2. **Format błędów a RFC 9457:**
   - `/api/v1` tikkera zwraca RFC 9457 (`application/problem+json`).
   - Warstwa Twilio zwraca format Twilio w `application/json` (wymagane `status` i `message`; tikker dołącza także opcjonalne `code` i `more_info`, które SDK mapują do wyjątków `TwilioRestException`).
   - Warstwa SMSEagle v1 `/http_api/*` zwraca plain text lub XML (wg `responsetype=text|xml`), a `/jsonrpc/sms` zwraca błędy pod `result` jako string (`simple`) albo obiekt `{"error_text": "...", "status": "error"}` (`extended`).
3. **Paginacja:**
   - Wewnętrzna paginacja kursorowa tikkera (`cursor`, `limit`) mapuje się naturalnie na `PageToken` (kursor API) + `Page` (stan klienta) + `PageSize` w Twilio oraz na `id_from` + `limit` w SMSEagle (przy numerycznym ID z C03; dokładny zestaw parametrów v2 po weryfikacji `W-SE-04`).
4. **Długie wiadomości (`split`):**
   - Gdy tikker działa ze strategią `split`, jedno żądanie tworzy N wiadomości. W Twilio `POST .../Messages.json` zwraca **jeden** obiekt Message — ADR 0006 (C01) musi zdecydować, który SID jest zwracany (np. pierwsza część z `num_segments = N`) lub czy dla warstwy compat domyślnie wymuszamy 1:1.
5. **Bezpieczeństwo danych logowania w query string (SMSEagle v1 i ewentualnie v2):**
   - W SMSEagle v1 poświadczenia w query (`access_token`, `login`, `pass`) są udokumentowanym transportem `GET`; w API v2 obsługa tokenu w query jest niepotwierdzona (`W-SE-02`).
   - Middleware logowania i audytu w C02 musi bezwzględnie maskować `access_token`, `access-token`, `pass`, `login` (oraz ewentualne `_access_token`, jeśli kiedykolwiek zostanie dopuszczone) w URL przed zapisem do `slog` i `AuditLog`, a przyjmowanie poświadczeń w query musi wymagać jawnej flagi `allow_query_credentials` (domyślnie `false` zgodnie z zasadą bezpiecznych domyślnych).

---

## 4. Zestawienie punktów `[WERYFIKACJA]`

Wszystkie poniższe **21 punktów** (8 dla Twilio, 13 dla SMSEagle) nie zostały potwierdzone dosłownie w surowym pliku OpenAPI ani na działającym urządzeniu/koncie (albo wymagają decyzji projektowej ADR 0006) i **nie wolno ich zgadywać** podczas prac nad C01/C10/C13/C20/C23:

| ID | API | Punkt do weryfikacji | Jak zweryfikować |
|---|---|---|---|
| **W-TW-02** | Twilio | Czy dzień miesiąca w polach RFC 2822 (`date_created`, `date_sent`, `date_updated`) jest zawsze dwucyfrowy z zerem wiodącym (`02` — `time.RFC1123Z`) czy jednocyfrowy dla dni 1–9 (`2`) | Realna odpowiedź Twilio / `twilio-oai` (jeśli detal jest kontraktowy) |
| **W-TW-03** | Twilio | Zachowanie tikkera przy nieznanych parametrach w `POST .../Messages.json` (Twilio dokumentuje `20001` jako ostrzeżenie o zignorowanych parametrach, nie HTTP 400) — wpływ na SDK wysyłające opcjonalne pola | Decyzja C01 + test z `twilio-python` i `twilio-node` (C13) |
| **W-TW-04** | Twilio | Zachowanie i kod błędu w tikkerze przy `DELETE .../Messages/{Sid}.json` dla wiadomości już ukończonych/niebędących w `queued` (lokalna decyzja kontraktowa pod PLAN C10; w Twilio `DELETE` usuwa ukończone zasoby, a `20009` blokuje nieukończone) | Decyzja kontraktowa w ADR 0006 (C01) |
| **W-TW-05** | Twilio | Formatowanie i semantyka filtrów pełnego znacznika czasu (`YYYY-MM-DDTHH:MM:SSZ`) przy potwierdzonych kluczach zapytań `DateSent<` i `DateSent>` generowanych przez `twilio-python` / `twilio-node` | Testy z SDK w C13 + realna odpowiedź Twilio (jeśli kontraktowe) |
| **W-TW-06** | Twilio | Wartości pól `start` i `end` w odpowiedzi `GET .../Messages.json`, gdy strona jest pusta (`messages: []`) | Realna odpowiedź Twilio / specyfikacja `twilio-oai` |
| **W-TW-07** | Twilio | Dokładny kod błędu Twilio i status HTTP zwracany przy brakującym zakresie tokenu (`403 Forbidden` vs `401 Unauthorized`, czy `20003` w obu przypadkach) | Realna odpowiedź / Twilio Error Dictionary |
| **W-TW-08** | Twilio | Edge-case'y normalizacji URI i kodowania procentowego w walidatorach `RequestValidator` (`twilio-python`, `twilio-node`, `twilio-php`) — ogólny algorytm (dosłowna kolejność query, porty zachowane dla SMS, userinfo wykluczone, sortowanie i deduplikacja powtórzonych wartości form per klucz) jest potwierdzony | Test krzyżowy z `RequestValidator` obu SDK (C11, C13) |
| **W-TW-09** | Twilio | Opcjonalne / dodatkowe klucze webhooków ponad zestaw bazowy: czy `StatusCallback` wysyła `ErrorMessage` obok `ErrorCode` oraz czy realne webhooki przychodzące dokładają `SmsStatus` / `ApiVersion` | Realny zrzut webhooków Twilio |
| **W-SE-01** | SMSEagle v2 | Docelowy model/wersja firmware i pełna lista ścieżek `/api/v2/messages/*` (poza potwierdzonym `POST /api/v2/messages/sms`, ogłoszonym `POST /api/v2/messages/sms_single_post` i zaobserwowanym w zgłoszeniu klienta `GET /api/v2/messages/inbox?id_from=…`): lista folderów, ścieżki statusu pojedynczej wiadomości, warianty `/sms/*`, pusta skrzynka | Wersjonowany plik OpenAPI 3.0 lub zanonimizowane zrzuty z urządzenia przed C01 |
| **W-SE-02** | SMSEagle v2 | Alternatywne transporty uwierzytelniania poza potwierdzonym nagłówkiem `access-token` i kluczem `access-token` w ciele (v5.02): obsługa query stringu i pisownia (`access-token` / `access_token` / `_access_token`), alternatywne klucze JSON, `Authorization: Bearer` oraz priorytet między nimi | Wersjonowany plik OpenAPI 3.0 / zrzut z urządzenia |
| **W-SE-03** | SMSEagle v2 | Dokładny kod HTTP przy sukcesie (szablon Zabbix akceptuje dowolne `2xx` i nie parsuje pól) oraz rzeczywisty schemat odpowiedzi JSON dla `POST /api/v2/messages/sms` i `POST /api/v2/messages/sms_single_post` (fikstura `v2_send_sms_response.json` jest syntetyczna) | Wersjonowany plik OpenAPI 3.0 / zrzut z urządzenia |
| **W-SE-04** | SMSEagle v2 | Obsługa parametru `offset` obok `id_from`/`id_to` i `limit` w `GET /api/v2/messages/{folder}` oraz dokładna semantyka granic ID (inkluzywne vs ekskluzywne) | Wersjonowany plik OpenAPI 3.0 / zrzut z urządzenia |
| **W-SE-05** | SMSEagle v2 | Dokładne nazwy, wielkość liter i typy pól obiektów zwracanych przez `GET /api/v2/messages/{folder}` (`ID` vs `id`, typ `id_folder`, format dat, pola `sent`/`outbox`/`error`) — fikstura `v2_inbox_response.json` jest syntetyczna | Wersjonowany plik OpenAPI 3.0 / zrzut z urządzenia |
| **W-SE-06** | SMSEagle v2 | Dokładne schematy JSON błędów dla kodów `400`, `401`, `403`, `404`, `422`, `5xx` (zgłoszenie klienta potwierdza wyłącznie `404` z `detail` dla pustego `inbox?id_from=…`; fikstury `v2_error_400.json` i `v2_error_401.json` są syntetyczne) | Wersjonowany plik OpenAPI 3.0 / zrzut z urządzenia |
| **W-SE-07** | SMSEagle v1 | Czy `/http_api/send_sms` w rzeczywistym firmware obsługuje nieudokumentowaną wartość `responsetype=json` (oficjalna referencja `/apiv1/` podaje dla HTTP wyłącznie `text` i `xml`), czy dodać ją jawnie jako rozszerzenie tikkera w ADR 0006 (por. PLAN C21) | Zrzut z rzeczywistego SMSEagle albo decyzja w ADR 0006 |
| **W-SE-08** | SMSEagle v1 | Kod HTTP zwracany przez `/http_api/*` przy błędach uwierzytelniania i walidacji (czy zawsze `200 OK` z treścią błędu, czy `401`/`400`) | Zrzut z urządzenia / testy z integracjami (C23) |
| **W-SE-09** | SMSEagle v1 | Układ odpowiedzi tekstowej i XML dla `/http_api/send_sms` z wieloma numerami w parametrze `to` | Zrzut z urządzenia / dokumentacja firmware |
| **W-SE-11** | SMSEagle v1 | Szczegóły `/jsonrpc/sms` nieobjęte przykładami `/apiv1/`: akceptowane typy nie-stringowe dla `modem_no` i flag, pozycyjne tablice `params`, błędy poziomu protokołu JSON-RPC, odsyłanie `"jsonrpc": "2.0"` i `"id"`, oraz status HTTP przy błędach | Zrzut z urządzenia / testy (C21, C23) |
| **W-SE-12** | SMSEagle webhook | Dokładny schemat ładunku JSON dla modułu `Automation > Webhooks` (sama nazwa `modemno`, pola `text_binary`/`status`, konfigurowalny kod sukcesu z domyślnym `200` oraz ponowienia przez 24 h zostały potwierdzone w podręczniku NXS 6.30) | Zrzut ładunku JSON z urządzenia w trybie Webhooks JSON |
| **W-SE-13** | SMSEagle v2 | Dokładne typy wire, wartości domyślne, obsługa aliasów (np. czy `highpriority` działa w v2, czy `modem_no` przyjmuje string/int/oba, czy `date` przyjmuje ISO 8601 obok `YYYYmmDDHHMM`, specyfikacja `encoding`/`validity`/`flash`/`oid`/`contacts`/`groups`) oraz kształt odpowiedzi przy `test: true` w v2 (`id: 0` jest potwierdzone tylko dla v1) | Wersjonowany plik OpenAPI 3.0 / zrzut z urządzenia |
| **W-SE-14** | SMSEagle v1 | Czy którekolwiek firmware SMSEagle obsługuje formularzowy `POST` (`application/x-www-form-urlencoded`) na `/http_api/send_sms` i `/http_api/read_sms` (`/apiv1/` dokumentuje tam wyłącznie `GET`), czy ma to być jawna decyzja zgodnościowa tikkera w C01/C21 | Zrzut z urządzenia albo decyzja w ADR 0006 (C01) |

*(Rozstrzygnięte w przeglądzie krzyżowym 2026-12-02 i usunięte z listy: dawne `W-TW-01` — potwierdzone w `twilio-python` i `twilio-node`, oraz dawne `W-SE-10` — próbki text/XML/JSON odczytu v1 są opublikowane w `/apiv1/`.)*

---

## 5. Spis fikstur w `testdata/compat/`

| Plik | Opis | Status weryfikacji |
|---|---|---|
| `testdata/compat/twilio/message_create_queued.json` | Odpowiedź `201 Created` na `POST .../Messages.json` (`status: queued`, `date_sent: null`, `price: null`, `price_unit: null`) | Schemat i typy potwierdzone [T1, T5]; wartości syntetyczne |
| `testdata/compat/twilio/message_sent.json` | Odpowiedź `200 OK` na `GET .../Messages/{Sid}.json` (`status: sent`) | Schemat i typy potwierdzone [T1, T5]; wartości syntetyczne |
| `testdata/compat/twilio/message_failed.json` | Zasób Message w stanie `failed` z `error_code: 30008` | Schemat i typy potwierdzone [T1, T5]; wartości syntetyczne |
| `testdata/compat/twilio/messages_list_page0.json` | Stronicowana odpowiedź `GET .../Messages.json?PageSize=2&Page=0` z `PageToken` | Schemat i typy potwierdzone [T1, T9]; wartości syntetyczne (por. W-TW-06 dla pustej strony) |
| `testdata/compat/twilio/error_auth_20003.json` | Błąd `401` (`code: 20003`) | Para kod/status i typy potwierdzone [T3, T18]; treść i `more_info` syntetyczne (`code`/`more_info` opcjonalne w ogólnym envelope) |
| `testdata/compat/twilio/error_invalid_to_21211.json` | Błąd `400` (`code: 21211`) | Para kod/status i typy potwierdzone [T6, T18]; treść i `more_info` syntetyczne |
| `testdata/compat/twilio/error_not_found_20404.json` | Błąd `404` (`code: 20404`) | Para kod/status i typy potwierdzone [T6, T18]; treść i `more_info` syntetyczne |
| `testdata/compat/twilio/error_rate_limit_20429.json` | Błąd `429` (`code: 20429`) | Para kod/status i typy potwierdzone [T6, T18]; mapowanie na limit per token to polityka tikkera; treść syntetyczna |
| `testdata/compat/twilio/signature_official_vector.json` | Oficjalny wektor testowy HMAC-SHA1 z `twilio-php` (`RequestValidatorTest.php`) | Potwierdzone dosłownie [T12] i zweryfikowane obliczeniowo |
| `testdata/compat/twilio/webhook_inbound_sms.json` | Żądanie `POST` (`application/x-www-form-urlencoded`) z bazowymi polami przychodzącymi (bez `SmsStatus`/`ApiVersion`) + `X-Twilio-Signature` | Pola bazowe potwierdzone [T13]; ładunek syntetyczny, skrót HMAC-SHA1 zweryfikowany obliczeniowo (por. W-TW-09) |
| `testdata/compat/twilio/webhook_status_callback.json` | Żądania `POST` `StatusCallback` (`sent` i `failed` z `ErrorCode`) + `X-Twilio-Signature` | Zgodne z publikowanymi przykładami Twilio [T14, T21]; ładunek syntetyczny, skróty HMAC-SHA1 zweryfikowane obliczeniowo (por. W-TW-09) |
| `testdata/compat/smseagle/v2_send_sms_request.json` | Żądanie `POST /api/v2/messages/sms` (`to`, `text`, `date` `YYYYmmDDHHMM`, string `modem_no`, int `priority`, bool `test`) | Częściowo potwierdzone szablonem Zabbix [S3]; typy wire i pozostałe pola opcjonalne — **[WERYFIKACJA: W-SE-13]** |
| `testdata/compat/smseagle/v2_send_sms_response.json` | Przykładowa odpowiedź (tablica JSON) na `POST /api/v2/messages/sms` | **SYNTHETIC — [WERYFIKACJA: W-SE-03]** (brak dowodu wire; Zabbix akceptuje dowolne `2xx`) |
| `testdata/compat/smseagle/v2_inbox_response.json` | Przykładowa odpowiedź `GET /api/v2/messages/inbox` (kolumny Gammu) | **SYNTHETIC — [WERYFIKACJA: W-SE-05]** (brak zrzutu wire v2) |
| `testdata/compat/smseagle/v2_error_400.json` | Przykładowy błąd `400 Bad Request` API v2 | **SYNTHETIC — [WERYFIKACJA: W-SE-06]** |
| `testdata/compat/smseagle/v2_error_401.json` | Przykładowy błąd `401 Unauthorized` API v2 | **SYNTHETIC — [WERYFIKACJA: W-SE-06]** |
| `testdata/compat/smseagle/v1_send_sms_response.txt` | Odpowiedź tekstowa `OK; ID=297` | Potwierdzone (`/apiv1/` [S8]) |
| `testdata/compat/smseagle/v1_send_sms_response.xml` | Odpowiedź XML sukcesu `/http_api/send_sms` | Potwierdzone (`/apiv1/` [S8]) |
| `testdata/compat/smseagle/v1_send_sms_error.xml` | Odpowiedź XML błędu `/http_api/send_sms` | Potwierdzone (`/apiv1/` [S8]) |
| `testdata/compat/smseagle/v1_jsonrpc_send_request.json` | Żądanie `POST /jsonrpc/sms` (`sms.send_sms`) z nazwanymi parametrami string (`"modem_no": "1"`) | Potwierdzone dla nazwanych stringów (`/apiv1/` [S8]; por. W-SE-11) |
| `testdata/compat/smseagle/v1_jsonrpc_send_response_simple.json` | Odpowiedź `simple` JSON-RPC (`OK; ID=297`) | Potwierdzone (`/apiv1/` [S8]) |
| `testdata/compat/smseagle/v1_jsonrpc_send_response_extended.json` | Odpowiedź `extended` JSON-RPC dla jednego odbiorcy (`message_id`, `status`) | Potwierdzone (`/apiv1/` [S8]; dla wielu odbiorców i błędów extended zob. §2.3) |
| `testdata/compat/smseagle/v1_jsonrpc_read_response.json` | Zanonimizowany przykład `sms.read_sms` (`sentitems`) uzupełniony o pola `UpdatedInDB`, `Text`, `Coding`, `StatusError`, `CreatorID`, string `id_folder` | Projekcja oparta na oficjalnym przykładzie `apisample_readsms_sentitems.json` [S10] (wariant extended: [S11]) |
| `testdata/compat/smseagle/v1_jsonrpc_error_auth.json` | Błąd uwierzytelniania JSON-RPC w trybie `simple` (`Invalid access token`) | Potwierdzone (`/apiv1/` [S8]; tryb `extended` zwraca obiekt z `error_text` i `status: "error"`) |
| `testdata/compat/smseagle/webhook_inbound_callback.json` | Parametry formularza `POST` przychodzącego SMS (Callback URL / Webhooks z `modemno`) | Nazwa `modemno` i pola bazowe potwierdzone (NXS 6.30 [S12]); schemat JSON `Automation > Webhooks` — **[WERYFIKACJA: W-SE-12]** |

---

## 6. Źródła

### Twilio
- **[T1]** Twilio Docs — Message Resource (Create, Fetch, List, Properties, Statuses, `price_unit` nullable): `https://www.twilio.com/docs/messaging/api/message-resource`
- **[T2]** Twilio Docs — Programmable Messaging API Reference: `https://www.twilio.com/docs/messaging/api`
- **[T3]** Twilio Docs — Error `20003` (Authentication / Permission Denied): `https://www.twilio.com/docs/api/errors/20003`
- **[T4]** Twilio Docs — Create a Message Resource (`ValidityPeriod`, `MaxPrice`, `ProvideFeedback`, `Attempt`, `MediaUrl`, `ContentSid`): `https://www.twilio.com/docs/messaging/api/message-resource#create-a-message-resource`
- **[T5]** Twilio Docs — Fetch a Message Resource JSON Examples (`num_media`, `num_segments`, `price`, `price_unit`, `subresource_uris`, `uri`): `https://www.twilio.com/docs/messaging/api/message-resource#fetch-a-message-resource`
- **[T6]** Twilio Docs — Error and Warning Dictionary (`20001` warning, `20404`, `20429`, `21211`, `21602`–`21617`, `30001`, `30008`): `https://www.twilio.com/docs/api/errors`, `https://www.twilio.com/docs/api/errors/20001`, `https://www.twilio.com/docs/api/errors/21211`, `https://www.twilio.com/docs/api/errors/20404`, `https://www.twilio.com/docs/api/errors/20429`
- **[T7]** Twilio Docs — Track Outbound Message Status (statusy i `StatusCallback`): `https://www.twilio.com/docs/messaging/guides/track-outbound-message-status`
- **[T8]** Twilio Docs — Read Multiple Message Resources (`DateSent`, `To`, `From`), Delete a Message Resource (`204`, Error `20009`): `https://www.twilio.com/docs/messaging/api/message-resource#read-multiple-message-resources`, `https://www.twilio.com/docs/api/errors/20009`
- **[T9]** Twilio Docs — REST API Paging Information (`PageSize`, `Page`, `PageToken`, `next_page_uri`, `previous_page_uri`, `first_page_uri`, `start`, `end`, `uri`): `https://www.twilio.com/docs/usage/twilios-response#response-formats-list-paging-information`
- **[T10]** Twilio Docs — Webhook Errors (`11200`, `17581`, `17585`): `https://www.twilio.com/docs/api/errors/11200`
- **[T11]** Twilio Docs — Security & Request Signing Algorithm (`X-Twilio-Signature`, HMAC-SHA1, query order, porty, userinfo, `bodySHA256`): `https://www.twilio.com/docs/usage/security`, `https://www.twilio.com/docs/usage/webhooks/webhooks-security`
- **[T12]** Twilio Official PHP SDK (`twilio/twilio-php`) — `RequestValidatorTest.php` (oficjalny wektor `RSOY…` oraz test duplikatów parametrów): `https://github.com/twilio/twilio-php/blob/main/tests/Twilio/Unit/RequestValidatorTest.php`
- **[T13]** Twilio Docs — Webhook Request Parameters for Incoming Messages (SID aliases, core fields, `MediaUrlN`/`MediaContentTypeN`, geo): `https://www.twilio.com/docs/messaging/guides/webhook-request`
- **[T14]** Twilio Docs — Outbound Message Status in Status Callbacks (`MessageStatus`, conditional `ErrorCode`, zalecane `200` bez ciała): `https://www.twilio.com/docs/messaging/guides/track-outbound-message-status`
- **[T15]** Twilio Docs — Webhooks Connection Overrides (timeout, domyślna liczba ponowień `1`, polityka `connect failure`): `https://www.twilio.com/docs/usage/webhooks/webhooks-connection-overrides`
- **[T16]** Twilio Official Python SDK (`twilio/twilio-python`) — Messages resource (`Messages.json`, `Messages/{Sid}.json`, klucze `DateSent<`/`DateSent>`): `https://raw.githubusercontent.com/twilio/twilio-python/main/twilio/rest/api/v2010/account/message/__init__.py`
- **[T17]** Twilio Official Node SDK (`twilio/twilio-node`) — Messages resource (`Messages.json`, `Messages/{Sid}.json`, klucze `DateSent<`/`DateSent>`): `https://raw.githubusercontent.com/twilio/twilio-node/main/src/rest/api/v2010/account/message.ts`
- **[T18]** Twilio Docs — Twilio's Response / Exceptions (wymagane `status` i `message`, opcjonalne `code` i `more_info`, format XML): `https://www.twilio.com/docs/usage/twilios-response#exceptions`
- **[T19]** Twilio Official Python SDK (`twilio/twilio-python`) — `request_validator.py` (sortowanie i deduplikacja wartości formularza per klucz): `https://raw.githubusercontent.com/twilio/twilio-python/main/twilio/request_validator.py`
- **[T20]** Twilio Docs — Messaging Webhooks (transport `GET` query vs `POST` form): `https://www.twilio.com/docs/usage/webhooks/messaging-webhooks`
- **[T21]** Twilio Help Center — Webhook delivery examples (`StatusCallback` z aliasami statusu i `ErrorCode`): `https://help.twilio.com/hc/en-us/articles/223134347-troubleshooting-webhook-delivery-for-conversations-or-chat`

### SMSEagle
- **[S1]** SMSEagle — API Reference Index (strona indeksowa API — nie jest źródłem szczegółowych schematów v2): `https://www.smseagle.eu/api/`
- **[S2]** SMSEagle — Interactive API v2 Reference (brak ekstraktowalnej surowej specyfikacji OpenAPI): `https://www.smseagle.eu/docs/apiv2/`
- **[S3]** SMSEagle Official Zabbix v2 Template (`smseagle/smseagle-zabbix-v2`, `media_smseagle.yaml`: `POST /api/v2/messages/sms`, nagłówek `access-token`, `to`, `text`, int `priority`, `YYYYmmDDHHMM`, string `modem_no`, bool `test`, akceptacja dowolnego `2xx`): `https://raw.githubusercontent.com/smseagle/smseagle-zabbix-v2/master/media_smseagle.yaml`
- **[S4]** SMSEagle Official n8n Integration Guide (`POST /api/v2/messages/sms`, nagłówek `access-token`): `https://www.smseagle.eu/integration-plugins/n8n-sms-and-voice-calls-integration/`
- **[S5]** SMSEagle Firmware Release Notes (API v2 od v5.0, body token `access-token` od v5.02, simple POST od v6.01, konfiguracja nazw parametrów webhooków): `https://smtp.smseagle.eu/software-updates/`
- **[S6]** SMSEagle Support Announcement — New API v2 simple POST endpoint (`sms_single_post`): `https://support.smseagle.eu/hc/en-us/community/posts/31530893219740-New-API-v2-endpoint-for-sending-sms`
- **[S7]** SMSEagle Support Portal — Customer report observing `GET /api/v2/messages/inbox?id_from=…` and `404` with `detail` on empty match: `https://support.smseagle.eu/hc/en-us/community/posts/31530899807388-API-v2-inbox-return-200-instead-of-404-when-no-messages-match-id-from`
- **[S8]** SMSEagle — Official API v1 Reference (HTTP `GET /http_api/send_sms` & `/http_api/read_sms` z `text`/`xml` i `sendingerror`; JSON-RPC `POST /jsonrpc/sms` z `simple`/`extended`, błędami i wieloma odbiorcami; `test` → `ID=0` w v1): `https://www.smseagle.eu/apiv1/`
- **[S9]** SMSEagle — Official Code Samples (aliasy `/index.php/http_api/send_sms` i przykłady integracji): `https://www.smseagle.eu/code-samples/`
- **[S10]** SMSEagle — Official JSON-RPC `sms.read_sms` (`sentitems`, simple) Sample: `https://www.smseagle.eu/docs/apisample_readsms_sentitems.json`
- **[S11]** SMSEagle — Official JSON-RPC `sms.read_sms` (`sentitems`, extended) Sample: `https://www.smseagle.eu/docs/apisample_readsms_sentitems-ext.json`
- **[S12]** SMSEagle NXS 6.30 Device Manual — Features & Webhooks (`modemno`, `text_binary`, `status`, konfigurowalny kod sukcesu z domyślnym `200`, ponowienia przez 24 h): `https://docs.smseagle.eu/en/docs/6.30/nxs-9700/06-smseagle-features.html`
