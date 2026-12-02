# Warstwy zgodności API: research specyfikacji Twilio i SMSEagle (C00)

Dokument zbiera wyniki badania specyfikacji zewnętrznych API dla warstwy zgodności z [PLAN §7](../PLAN.md#7-warstwy-zgodności-api-twilio-smseagle-smtpsms):
**Twilio Programmable Messaging API (`2010-04-01`)** oraz **SMSEagle API (v2 i v1)**.
Stanowi wejście do ADR 0006 i kontraktów `api/compat/` (zadanie **C01**) oraz zadań implementacyjnych **C10–C23** i analizy **C30**.

## Metodologia i statusy

- Research wykonano 2026-12-02 na podstawie publicznej dokumentacji Twilio (`twilio.com/docs`), oficjalnych repozytoriów SDK Twilio (`twilio-php`), dokumentacji SMSEagle (`smseagle.eu/api`, podręczników API v1/v2) oraz oficjalnych integracji (Zabbix `smseagle-zabbix-v2`).
- Każda informacja, której **nie udało się potwierdzić dosłownie** w autorytatywnym źródle (np. bezpośredni schemat z pliku OpenAPI urządzenia SMSEagle lub zachowanie brzegowe), jest oznaczona znacznikiem **`[WERYFIKACJA]`** i zebrana w [sekcji 4](#4-zestawienie-punktów-weryfikacja).
- Przykładowe ładunki i wektory testowe znajdują się w [`testdata/compat/`](../../testdata/compat/). Wszystkie numery, tokeny, SID-y i domeny w fiksturach są syntetyczne (zanonimizowane).
- Zakres wyłączeń wg decyzji właściciela ([PLAN §7.1](../PLAN.md#71-decyzje-właściciela-2026-12-02-wejście-do-adr-0006)): poza zakresem tikkera są MMS, Messaging Services, status `delivered` (do czasu raportów doręczenia), konta podrzędne oraz auto-odpowiedzi TwiML.

---

## 1. Twilio Programmable Messaging API (`2010-04-01`)

### 1.1 Transport, ścieżki i uwierzytelnianie

- **Bazowy prefiks Twilio:** `/2010-04-01/Accounts/{AccountSid}/Messages.json` (zasób listy) oraz `/2010-04-01/Accounts/{AccountSid}/Messages/{MessageSid}.json` (pojedyncza wiadomość) [T1, T2].
  - W tikkerze (PLAN §7.1 pkt 3): główny prefiks `/compat/twilio/2010-04-01/…` oraz opcjonalny alias w korzeniu `/2010-04-01/…`.
  - Sufiks `.json` wymusza odpowiedź JSON (`application/json`). Brak sufiksu w Twilio domyślnie zwraca XML [WERYFIKACJA: W-TW-01, czy oficjalne SDK `twilio-python`/`twilio-node` zawsze używają sufiksu `.json`].
- **Uwierzytelnianie:** HTTP Basic Auth (`Authorization: Basic <base64(AccountSid:AuthToken)>`) [T3].
  - W tikkerze (PLAN §7.1 pkt 1): nazwa użytkownika to deterministyczny `AccountSid` (`AC` + 32 znaki hex z ID tokenu), hasło to token API `tkr_…` z zakresem `sms:send`/`sms:read`; `{AccountSid}` w ścieżce musi pasować do tokenu.
- **Format żądań `POST`:** `application/x-www-form-urlencoded` (oficjalne SDK wysyłają formularz URL-encoded, nie JSON) [T1].
- **Daty i nagłówki HTTP:**
  - Pola dat w zasobie Message (`date_created`, `date_sent`, `date_updated`) używają formatu **RFC 2822 w strefie GMT/UTC** (`+0000`), np. `"Thu, 24 Aug 2023 05:01:45 +0000"` [T1, T2]. W Go odpowiada to stałej `time.RFC1123Z` (z dniem miesiąca dwucyfrowym `02`, np. `Mon, 02 Jan 2006 15:04:05 -0700`, w UTC `+0000`) — warto potwierdzić w C10, czy Twilio zawsze dopełnia dzień zerem (`02` vs `2`) [WERYFIKACJA: W-TW-02].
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

Uwaga: Twilio przy nieznanych parametrach może generować ostrzeżenie `20001` (ignorowane parametry) zamiast błędu [T6]. W C01 warto rozstrzygnąć, czy nieznane parametry są ignorowane (zgodność z SDK wysyłającymi dodatkowe pola opcjonalne), czy odrzucane [WERYFIKACJA: W-TW-03].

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
| `price` | string | **tak** | Koszt wiadomości jako napis dziesiętny (ujemny przy obciążeniu) lub `null` przed rozliczeniem [T5] | `null` (własna karta SIM) |
| `price_unit` | string | nie | Kod waluty ISO 4217 (np. `"USD"`) [T2, T5] | `"USD"` (lub `"PLN"` — do ustalenia w ADR 0006; SDK tolerują dowolny kod waluty, `null` może powodować niespodzianki w części klientów) |
| `status` | string | nie | Status cyklu życia wiadomości (patrz niżej) | Mapowanie z `domain.MessageStatus` |
| `subresource_uris` | object | nie | Mapa URI podzasobów, m.in. `{"media": "/2010-04-01/Accounts/{AC}/Messages/{SM}/Media.json"}` [T2, T5] | Obiekt z kluczem `"media"` (względem aktywnego prefiksu) |
| `to` | string | nie | Numer odbiorcy (E.164) | Dla `out`: `Message.Peer`; dla `in`: numer/etykieta kanału |
| `uri` | string | nie | Względny URI zasobu, np. `"/2010-04-01/Accounts/{AC}/Messages/{SM}.json"` [T5] | Ścieżka zasobu z uwzględnieniem prefiksu żądania |

**Statusy wiadomości w Twilio [T7]:**
- Wychodzące: `accepted` (tylko Messaging Services), `scheduled`, `canceled` (w Twilio dotyczy anulowanej wiadomości zaplanowanej), `queued`, `sending`, `sent`, `delivered`, `undelivered`, `failed`.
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
  - **Świadome odstępstwo w tikkerze (PLAN C10):** `DELETE .../Messages/{Sid}.json` anuluje wiadomość w kolejce (`queued` → `cancelled`), analogicznie do `DELETE /api/v1/messages/{id}`. Zachowanie dla wiadomości już wysłanych (`409`/`400` z kodem `20009` lub podobnym) należy utrwalić w ADR 0006 (C01) [WERYFIKACJA: W-TW-04].
- **Lista i filtry (`GET /2010-04-01/Accounts/{AccountSid}/Messages.json`) [T8]:**
  - `To` — filtr po numerze odbiorcy (E.164).
  - `From` — filtr po numerze nadawcy.
  - `DateSent` — filtr daty: dokładny `DateSent=YYYY-MM-DD`, zakresowy `DateSent<=YYYY-MM-DD` (URL-encoded `DateSent%3C=`) oraz `DateSent>=YYYY-MM-DD` (`DateSent%3E=`) [T8].
  - `[WERYFIKACJA: W-TW-05]` Czy Twilio akceptuje również ścisłe operatory `DateSent<` i `DateSent>` (bez `=`) oraz pełne znaczniki czasu ISO 8601 (`YYYY-MM-DDTHH:MM:SSZ`), a także jak SDK `twilio-python`/`twilio-node` serializują `date_sent_before` / `date_sent_after` (z `<=`/`>=` czy `<`/`>`).

### 1.5 Stronicowanie (Pagination)

Zasób listy `GET .../Messages.json` używa modelu stronicowania Twilio z metadanymi i linkami względnymi [T9]:

- **Parametry zapytania:**
  - `PageSize` (integer) — liczba rekordów na stronie; domyślnie `50`, maksimum `1000` [T9].
  - `Page` (integer, 0-indeksowane) — numer strony (pierwsza strona to `0`) [T9].
  - `PageToken` (string) — nieprzezroczysty token kursora generowany przez serwer i osadzany w `next_page_uri` / `previous_page_uri` [T9]. (Twilio odradza ręczną nawigację samym `Page` na dużych tabelach i zaleca korzystanie z `next_page_uri` z `PageToken` — dobrze pasuje do kursorowej paginacji tikkera!).
- **Pola odpowiedzi listy JSON [T9]:**
  - `messages`: tablica obiektów Message.
  - `uri`: względny URI bieżącej strony (z parametrami zapytania).
  - `first_page_uri`: względny URI pierwszej strony (`Page=0`).
  - `previous_page_uri`: względny URI poprzedniej strony albo `null` na pierwszej stronie.
  - `next_page_uri`: względny URI następnej strony (z `PageToken`) albo `null` na ostatniej stronie.
  - `page`: integer, numer bieżącej strony (od `0`).
  - `page_size`: integer, żądany/efektywny rozmiar strony.
  - `start`: integer, 0-indeksowany offset pierwszego elementu na stronie (dla pustej strony `[WERYFIKACJA: W-TW-06]` — czy `start=0, end=0`).
  - `end`: integer, 0-indeksowany offset ostatniego elementu na stronie.

### 1.6 Format i kody błędów Twilio

Błędy REST API Twilio zwracają JSON (nie RFC 9457 `application/problem+json` jak `/api/v1`) z czterema polami [T6]:

```json
{
  "code": 21211,
  "message": "The 'To' phone number is not a valid phone number.",
  "more_info": "https://www.twilio.com/docs/errors/21211",
  "status": 400
}
```

- `code` (integer): wewnętrzny kod błędu Twilio.
- `message` (string): czytelny opis błędu.
- `more_info` (string): URL do dokumentacji błędu (`https://www.twilio.com/docs/errors/<code>`).
- `status` (integer): kod statusu HTTP (zgodny ze statusem odpowiedzi HTTP).

**Katalog istotnych kodów błędów Twilio [T6, T8, T10]:**

| Kod | HTTP | Nazwa / znaczenie w Twilio | Kontekst w tikkerze |
|---|---|---|---|
| `11200` | — (webhook) | HTTP retrieval failure (błąd/timeout żądania webhooka) | Logowanie/diagnostyka błędów `StatusCallback` |
| `12100` | 500 (webhook) | Document parse failure (błędny XML TwiML w odpowiedzi webhooka) | Poza zakresem tikkera (brak parsowania TwiML wg PLAN §7.1 pkt 5) |
| `17581` / `17585` | — (webhook) | Status callback timed out / redirect limit exceeded | Diagnostyka `StatusCallback` |
| `20001` | 400 (lub warning) | Unknown parameters | Nieznany parametr zapytania |
| `20003` | 401 | Authenticate / Permission Denied | Brak/zły token, niezgodny `AccountSid` w ścieżce, brak zakresu |
| `20009` | 400/409 | Cannot delete this resource before it is complete | Próba usunięcia nieukończonego zasobu (patrz W-TW-04) |
| `20404` | 404 | The requested resource was not found | Nieznany `MessageSid` lub ścieżka |
| `20429` | 429 | Too Many Requests | Limit żądań API per token (`TIKKER_API_RATE_LIMIT`) |
| `21211` | 400 | Invalid 'To' Phone Number | `invalid_phone_number` z tikkera |
| `21602` | 400 | Message body is required | Puste `Body` |
| `21603` | 400 | A 'From' or 'MessagingServiceSid' parameter is required | Brak `From` (lub nieobsługiwany `MessagingServiceSid`) |
| `21604` | 400 | The destination 'To' phone number is required | Brak `To` |
| `21606` | 400 | The 'From' phone number is not a valid, SMS-capable Twilio number | Nieznany/wyłączony kanał dla `From` |
| `21617` | 400 | The concatenated message body exceeds the 1600 character limit | Przekroczony limit długości/segmentów (`too_many_segments`) |
| `30001` | — (async) | Queue overflow | Przepełnienie kolejki (w `error_code` zasobu/callbacka) |
| `30008` | — (async) | Unknown error (carrier delivery failure) | Ogólny błąd wysyłki modemu/RouterOS (`failed`) |

`[WERYFIKACJA: W-TW-07]` Brakujący zakres (`sms:send` vs `sms:read`) w Twilio — kod HTTP `403 Forbidden` z kodem `20003` (czy `20003` występuje zarówno przy 401 jak i 403 — dokumentacja Twilio wymienia `20003` dla *Permission Denied / Authenticate*; do weryfikacji dokładny kod używany przez SDK przy 403).

### 1.7 Podpis `X-Twilio-Signature` (HMAC-SHA1)

Algorytm podpisu żądań webhookowych (`StatusCallback` i webhook przychodzący) wg dokumentacji Twilio i oficjalnych testów `twilio-php` (`RequestValidatorTest.php`) [T11, T12]:

1. Weź **pełny kanoniczny URL** żądania: schemat (`https`/`http`), host, jawny port (jeśli występował w skonfigurowanym URL), ścieżka oraz ewentualny query string (dokładnie w postaci wysłanej).
   - Porty domyślne (`:443` dla HTTPS, `:80` dla HTTP) **nie** są dopisywane, jeśli nie było ich w URL webhooka [T11].
   - `[WERYFIKACJA: W-TW-08]` Zachowanie walidatorów SDK (`twilio-python`, `twilio-node`, `twilio-php`) przy query stringu w URL: czy query string w podpisie jest brany dosłownie jak w URL, czy sortowany (część źródeł wspomina sortowanie query przed wysłaniem, ale oficjalny wektor `twilio-php` używa `?foo=1&bar=2` **bez** sortowania `bar` przed `foo`! Wynika z tego, że podpisuje się dosłowny URL taki, jaki został wysłany w żądaniu HTTP).
2. Dla żądania `POST` z `Content-Type: application/x-www-form-urlencoded`:
   - Wyodrębnij wszystkie parametry formularza (zdekodowane klucze i wartości).
   - Posortuj klucze **leksykograficznie** w porządku bajtowym / kodów znaków ASCII/UTF-8 (wielkie litery przed małymi, np. `AccountSid`, `ApiVersion`, `Body`, `From`, `MessageSid`, …) [T11].
   - Do łańcucha URL doklej kolejno `klucz` + `wartość` **bez żadnych separatorów** (`=`, `&`).
   - Przy wielu wartościach dla tego samego klucza (w SMS tikkerze nie występuje, bo wszystkie klucze są pojedyncze) wszystkie pary są dołączane kolejno [T11].
   - Dla `POST` z `application/json` (poza zakresem SMS Twilio, ale warto odnotować): do URL dopisuje się parametr query `bodySHA256=<hex sha256 raw body>` i nie dokleja się ciała [T11].
3. Oblicz `HMAC-SHA1(klucz = AuthToken / sekret podpisu, dane = złożony łańcuch UTF-8)` [T11].
4. Zakoduj wynik binarny (20 bajtów) w standardowym **Base64** i umieść w nagłówku `X-Twilio-Signature` [T11].

**Oficjalny wektor testowy (`twilio-php` `RequestValidatorTest.php`, zweryfikowany obliczeniowo):**
- Sekret: `12345`
- URL: `https://mycompany.com/myapp.php?foo=1&bar=2`
- Parametry POST: `CallSid=CA1234567890ABCDE`, `Caller=+14158675309`, `Digits=1234`, `From=+14158675309`, `To=+18005551212`
- Złożony ciąg: `https://mycompany.com/myapp.php?foo=1&bar=2CallSidCA1234567890ABCDECaller+14158675309Digits1234From+14158675309To+18005551212`
- Oczekiwany nagłówek `X-Twilio-Signature`: `RSOYDt4T1cUTdK1PDd93/VVr8B8=` (zapisany w [`testdata/compat/twilio/signature_official_vector.json`](../../testdata/compat/twilio/signature_official_vector.json)).

Uwaga dla tikkera (PLAN §7.1 pkt 2): ponieważ tikker przechowuje tylko hash SHA-256 tokenu API, podpis `X-Twilio-Signature` korzysta z osobnego, szyfrowanego sekretu podpisu (przechowywanego przez `internal/secrets`), który użytkownik przepisuje do walidatora po swojej stronie.

### 1.8 Webhook przychodzący (Incoming SMS)

Gdy nadchodzi SMS, Twilio wysyła `POST` (lub skonfigurowany `GET`) z `Content-Type: application/x-www-form-urlencoded` oraz nagłówkiem `X-Twilio-Signature` [T13]:

- **Parametry formularza:**
  - `MessageSid` — 34-znakowy SID wiadomości (`SM…`).
  - `SmsSid` — wartość identyczna z `MessageSid` (kompatybilność wsteczna).
  - `SmsMessageSid` — wartość identyczna z `MessageSid`.
  - `AccountSid` — 34-znakowy SID konta (`AC…`).
  - `From` — numer nadawcy w E.164.
  - `To` — numer odbiorcy (kanał tikkera).
  - `Body` — treść odebranego SMS-a.
  - `NumMedia` — `"0"` (dla SMS bez załączników).
  - `NumSegments` — liczba segmentów jako string (np. `"1"`).
  - `SmsStatus` — `"received"`.
  - `ApiVersion` — `"2010-04-01"`.
  - Opcjonalne pola geolokalizacyjne (`FromCity`, `FromState`, `FromZip`, `FromCountry`, `ToCity`, `ToState`, `ToZip`, `ToCountry`) — puste lub pomijane, gdy operator ich nie dostarcza [T13].
- **Odpowiedź i ponowienia w Twilio:** Twilio oczekuje `200 OK` z dokumentem TwiML (`<Response/>` lub instrukcją odpowiedzi) i domyślnie **nie ponawia** żądania na główny URL (zamiast tego używa Fallback URL) [T13].
- **Zachowanie w tikkerze (C12, PLAN §7.1 pkt 5):** tikker wysyła webhook `format: twilio` z powyższymi parametrami form i podpisem `X-Twilio-Signature`, **nie parsuje TwiML** (brak auto-odpowiedzi) i stosuje istniejący mechanizm kolejki webhooków z ponowieniami (`internal/webhook`, por. [webhooks.md](../webhooks.md)).

### 1.9 Zachowanie `StatusCallback`

- **Żądanie:** `POST` z `Content-Type: application/x-www-form-urlencoded` i podpisem `X-Twilio-Signature` [T14].
- **Parametry formularza [T14]:**
  - `MessageSid`, `SmsSid` — SID wiadomości (`SM…`).
  - `MessageStatus`, `SmsStatus` — bieżący status (`queued`, `sending`, `sent`, `failed`; `delivered`/`undelivered` poza zakresem tikkera).
  - `AccountSid`, `From`, `To`, `ApiVersion` (`"2010-04-01"`).
  - `ErrorCode` — obecny **wyłącznie**, gdy status to `failed` (lub `undelivered`); na statusach pomyślnych parametr jest pomijany [T14].
  - `[WERYFIKACJA: W-TW-09]` Czy `StatusCallback` w Twilio zawiera pole `ErrorMessage`, czy wyłącznie `ErrorCode`, oraz czy `MessageSid`/`SmsSid` zawsze występują razem ze wszystkimi statusami.
- **Kody HTTP akceptowane jako sukces:** dowolny **`2xx`** (Twilio zaleca `204 No Content` lub `200 OK`; treść odpowiedzi jest ignorowana) [T15].
- **Timeout i przekierowania:** w Twilio łączny timeout wynosi maksymalnie **15 s**; Twilio podąża za przekierowaniami `3xx` do limitu (ostrzeżenie `17585`) [T15]. W tikkerze (zgodnie z polityką SSRF w [webhooks.md](../webhooks.md)) przekierowania nie są śledzone, a adresy prywatne/loopback są blokowane poza `TIKKER_ALLOWED_HTTP_HOSTS`.
- **Ponowienia:** standardowe `StatusCallback` w Twilio bez skonfigurowanych *Webhook Connection Overrides* nie ponawiają na ten sam URL po błędzie [T15]. W tikkerze (PLAN C11) `StatusCallback` realizuje gwarancję **at-least-once z trwałą dzierżawą i wykładniczym backoffem** (wzorzec `internal/webhook` / `mail_outbox`), traktując `2xx` jako sukces, a timeout/`5xx`/`408`/`429` jako błędy do ponowienia.

---

## 2. SMSEagle API (v2 i v1)

SMSEagle udostępnia dwie generacje API: nowoczesne **API v2** (REST/JSON, OpenAPI 3.0, dostępne od oprogramowania SMSEagle v5.0+) oraz starsze **API v1** składające się z **HTTP API** (`/http_api/*`) i **JSON-RPC API** (`/jsonrpc/*`) [S1, S2].

> **Kluczowe odkrycie researchu (wpływ na C01 i C20):**
> W [PLAN §7](../PLAN.md) i założeniach wstępnych wymieniano ścieżki `/api/v2/messages/send_sms` oraz `/api/v2/messages/get_message`. W oficjalnej dokumentacji SMSEagle API v2 (`smseagle.eu/api`, OpenAPI 3.0) ścieżki te **nie występują** — oficjalnym endpointem wysyłki jest **`POST /api/v2/messages/sms`** (a od firmware 6.01 dodatkowo `POST /api/v2/messages/sms_single_post` z polem `to` jako stringiem), odczyt folderów odbywa się przez **`GET /api/v2/messages/{folder}`** (`inbox`, `outbox`, `sent`, `error`, `delivered`), a sprawdzenie statusu przez **`GET /api/v2/messages/status`** / `GET /api/v2/messages/sms/{id}` [S1, S3, S4]. Dokładny wykaz ścieżek wymaga potwierdzenia na zrzucie OpenAPI z urządzenia (`[WERYFIKACJA: W-SE-01]`).

### 2.1 SMSEagle API v2 (REST / JSON)

#### Uwierzytelnianie

Token dostępu (API key generowany w Web-GUI SMSEagle z uprawnieniami ACL per operacja, np. *Send SMS*, *Read Messages*) można przekazać na trzy sposoby [S1, S3]:
1. **Nagłówek HTTP (zalecany):** `access-token: <token>` (w części opisów również `Access-Token` — nagłówki HTTP są niewrażliwe na wielkość liter; dokumentacja wspomina także `Authorization: Bearer <token>` [WERYFIKACJA: W-SE-02]).
2. **Parametr query:** `?access-token=<token>` lub `?access_token=<token>` (`[WERYFIKACJA: W-SE-02]` dokładna nazwa parametru w query w API v2; w tikkerze przyjmowanie w query powinno wymagać tej samej flagi `allow_query_credentials` i redakcji jak w v1).
3. **Pole w ciele JSON:** `"access-token"` / `"access_token"` (do potwierdzenia w OpenAPI `[WERYFIKACJA: W-SE-02]`).

#### Wysyłka SMS (`POST /api/v2/messages/sms`)

- **Nagłówki:** `Content-Type: application/json`, `access-token: <token>`.
- **Kod odpowiedzi HTTP przy sukcesie:** `200 OK` (zwracana jest **tablica JSON** z wynikiem dla każdego odbiorcy) [S3, S5]. `[WERYFIKACJA: W-SE-03]` Czy w nowszych wersjach firmware zwracany jest `200 OK` czy `201 Created`, oraz czy wynik przy jednym odbiorcy jest zawsze tablicą jednoelementową `[ { ... } ]`.
- **Pola żądania JSON [S3, S6]:**

| Pole | Typ JSON | Wymagane | Opis wg dokumentacji SMSEagle API v2 | Uwagi dla tikkera |
|---|---|---|---|---|
| `to` | `string[]` | tak (albo `contacts`/`groups`) | Lista numerów odbiorców w formacie międzynarodowym, np. `["+48500100200"]` | Każdy element → osobna wiadomość tikkera |
| `contacts` / `groups` | `integer[]` | nie | ID kontaktów/grup książki adresowej SMSEagle | Poza zakresem tikkera (brak książki adresowej) |
| `text` | `string` | tak | Treść SMS | `body` |
| `encoding` | `string` | nie | `"standard"` (GSM-7, domyślnie) lub `"unicode"` (UCS-2) [S6] | Mapowanie na tryb kodowania/transliteracji |
| `modem_no` | `integer` | nie | Numer fizycznego modemu w urządzeniach wielomodemowych (od `1`) [S6] | Mapowanie `modem_no` → kanał tikkera (C20) |
| `priority` (`highpriority`) | `integer` | nie | Priorytet w kolejce (`0`–`9`; w starszych wersjach v2 `highpriority`) [S6] | Akceptować opcjonalnie (kolejka FIFO w tikkerze) |
| `date` | `string` | nie | Planowana data wysyłki `YYYY-MM-DDThh:mm:ssZ` [S6] | Poza zakresem lub odrzucić w C01 |
| `validity` | `string` | nie | Czas ważności SMS, np. `"30m"`, `"1h"`, `"1d"`, `"max"` [S6] | Opcjonalnie mapować na `expires_at` |
| `flash` | `boolean` | nie | Flash SMS (`false` domyślnie) [S6] | Poza zakresem (RouterOS nie wspiera dla standardowej ścieżki) |
| `oid` | `string` (≤36) | nie | Identyfikator użytkownika (UUID/varchar 36) do korelacji [S6] | Mapowanie na `client_ref` |
| `test` | `boolean` | nie | Tryb symulacji bez fizycznej wysyłki (zwraca `id: 0`) [S6] | Do decyzji w ADR 0006 |

- **Wariant `POST /api/v2/messages/sms_single_post` (od firmware 6.01):** przyjmuje `to` jako pojedynczy `string` zamiast tablicy [S7].
- **Format odpowiedzi JSON (tablica per odbiorca) [S5]:**

```json
[
  {
    "status": "queued",
    "message": "OK",
    "number": "+48500100200",
    "id": 1821
  }
]
```

Uwaga: pole `id` to **liczba całkowita** (int64), co uzasadnia zadanie **C03** (numeryczne ID wiadomości dla SMSEagle w bazie SQLite). Część nieoficjalnych przykładów podaje również pole `modem_no` w odpowiedzi — dokładny schemat obiektu odpowiedzi wymaga potwierdzenia z OpenAPI SMSEagle (`[WERYFIKACJA: W-SE-03]`).

#### Odczyt wiadomości i statusu (`GET /api/v2/messages/{folder}`, status)

- **Foldery (`GET /api/v2/messages/{folder}`):** dozwolone wartości `folder`: `inbox`, `outbox`, `sent`, `error`, `delivered` [S3, S4].
  - Dokumentacja wspomina także wariant z `/sms/` w ścieżce (`GET /api/v2/messages/sms/{folder}`, `GET /api/v2/messages/sms/{id}`, `GET /api/v2/messages/sms/count`) oraz `GET /api/v2/messages/status/{id}` — rozbieżność między źródłami wymaga sprawdzenia pliku OpenAPI urządzenia (`[WERYFIKACJA: W-SE-01]`).
- **Parametry filtrowania i stronicowania (`GET /api/v2/messages/{folder}`) [S4]:**
  - `id_from` (integer `>= 1`) — minimalne ID wiadomości (stronicowanie przyrostowe).
  - `id_to` (integer `>= 1`) — maksymalne ID wiadomości.
  - `limit` (integer `>= 1`) — maksymalna liczba zwracanych rekordów.
  - `offset` — wskazywany w opisach ogólnych, brak potwierdzenia w oficjalnej tabeli parametrów `/api/v2/messages/{folder}` (`[WERYFIKACJA: W-SE-04]`).
  - `number` (string) — numer nadawcy/odbiorcy.
  - `date_from`, `date_to` (string `YYYY-MM-DDThh:mm:ssZ`).
  - `unread` (`0` lub `1`, dla `inbox`).
  - `sender_name` (string), `attachments` (`0`/`1`), `modem_no` (integer).
- **Schemat obiektu wiadomości (oparty na kolumnach bazy Gammu/PostgreSQL SMSEagle) [S8]:**
  - Przykładowe pola dla `inbox`: `ID` (int), `UpdatedInDB`, `ReceivingDateTime` (`"YYYY-MM-DD HH:MM:SS"`), `SendingDateTime` (`null`), `SenderNumber`, `Text` (hex/surowy), `TextDecoded` (jawny tekst), `Coding` (`"Default_No_Compression"` / `"Unicode_No_Compression"`), `UDH`, `SMSCNumber`, `Class`, `RecipientID`, `Processed`, `id_folder`, `folder` (`"inbox"`), `status` (`"read"`/`"unread"`), `readed` (boolean), `oid`.
  - Dla `sent`/`outbox`/`error`: zamiast `SenderNumber` występuje `DestinationNumber`, wypełniane jest `SendingDateTime` oraz `Status` (np. `SendingOK`, `SendingOKNoReport`, `DeliveryOK`, `SendingError`) — dokładna lista nazw pól i wielkości liter w v2 (`ID` vs `id`, `DestinationNumber` vs `Number`) wymaga sprawdzenia w OpenAPI (`[WERYFIKACJA: W-SE-05]`).

#### Kody HTTP i format błędów w API v2

- **Kody HTTP [S3, S4]:** `200 OK`, `400 Bad Request` (zła składnia/brak wymaganych pól), `401 Unauthorized` (brak lub błędny token), `403 Forbidden` (brak uprawnienia ACL), `404 Not Found` (brak zasobu lub pusta kolekcja przy części zapytań z `id_from`), `422 Unprocessable Entity` (błąd walidacji), `5xx` (błąd wewnętrzny).
- **Schemat JSON błędu:** w dostępnych publicznych źródłach nie potwierdzono dosłownego, jednolitego schematu JSON błędu dla wszystkich kodów `4xx`/`5xx` (spotykane warianty to `{"message": "..."}`, `{"status": "error", "code": ..., "message": "..."}` oraz `{"detail": "..."}`). Wymaga to weryfikacji przeciw plikowi OpenAPI z SMSEagle (`[WERYFIKACJA: W-SE-06]`).

### 2.2 SMSEagle API v1 — HTTP API (`/http_api/*`)

Starsze API szeroko wykorzystywane w skryptach Nagios, PRTG, Icinga i legacy integracjach [S2, S9].

#### Wysyłka (`GET` lub `POST /http_api/send_sms` oraz `/index.php/http_api/send_sms`)

- **Metody HTTP:** zarówno `GET` (parametry w query string), jak i `POST` (`application/x-www-form-urlencoded`) [S9].
- **Uwierzytelnianie:**
  - `access_token` (zalecane w v1) **albo** para `login` + `pass` [S9].
  - **Bezpieczeństwo (PLAN §7.1 pkt 4):** przesyłanie poświadczeń w query string w GET wymaga w tikkerze jawnej flagi konfiguracyjnej `allow_query_credentials` oraz redakcji parametrów `access_token`, `pass`, `login` w logach HTTP i audycie!
- **Parametry [S9, S10]:**
  - `to` (wymagany): numer odbiorcy lub wiele numerów rozdzielonych przecinkami.
  - `message` (wymagany): treść wiadomości (URL-encoded).
  - `unicode` (`0` domyślnie, `1` = Unicode/UCS-2).
  - `flash` (`0` domyślnie, `1` = Flash SMS).
  - `modem_no` (integer, wybór modemu).
  - `highpriority` (`0` normalny, `1`–`9` wyższy priorytet).
  - `date` (`YYYYmmDDHHMM` — planowanie wysyłki).
  - `oid` (varchar 36 — identyfikator użytkownika).
  - `validity` (`1h`, `1d`, `max` itd.).
  - `responsetype`: format odpowiedzi — potwierdzone w dokumentacji wartości to **`text`** (domyślny), **`xml`** oraz **`simple`** / **`extended`** (rozszerzony JSON) [S9, S10, S11].
    - `[WERYFIKACJA: W-SE-07]` Czy `/http_api/send_sms` akceptuje dosłowną wartość `responsetype=json` (wymienioną w PLAN C21), czy zwraca JSON dopiero przy `responsetype=extended` (albo obu).
- **Formaty odpowiedzi `send_sms` [S9, S10]:**
  - `responsetype=text` (domyślny, HTTP `200 OK` również przy błędach logicznych `[WERYFIKACJA: W-SE-08]`):
    - Sukces: `OK; ID=297` (przy wielu numerach w `to`: oddzielne linie lub `OK; ID=297; ID=298` — `[WERYFIKACJA: W-SE-09]`).
    - Błąd: tekst komunikatu, np. `Invalid login or password`, `Invalid access token`, `Wrong parameters` [S10].
  - `responsetype=xml`:
    - Sukces: `<xml><message_id>297</message_id><status>ok</status></xml>` [S10].
    - Błąd: `<xml><error_text>Invalid access token</error_text><status>error</status></xml>` [S10].
  - `responsetype=extended`: obiekt JSON ze statusem i `message_id` (por. JSON-RPC niżej).

#### Odczyt (`GET`/`POST /http_api/read_sms`)

- **Parametry [S12]:** `access_token` (lub `login`+`pass`), `folder` (wymagany: `inbox`, `sentitems`, `outbox`, `sendingerror`), `idfrom`, `idto`, `from`, `to`, `datefrom`, `dateto` (`YYYYmmDDHHMMSS`), `limit`, `unread` (`1`), `responsetype` (`text`|`xml`), `createdby`, `modem_no`.
- **Brak wyników:** `No data to display` (w XML odpowiednik z `<error_text>No data to display</error_text><status>error</status>`) [S12].
- `[WERYFIKACJA: W-SE-10]` Dokładny szablon tekstowy i XML pojedynczego rekordu zwracanego przez `/http_api/read_sms` (kolejność pól, separatory linii, nazwy tagów XML).

### 2.3 SMSEagle API v1 — JSON-RPC (`/jsonrpc/sms`)

- **Endpoint:** `POST /jsonrpc/sms` (lub `/index.php/jsonrpc/sms`), `Content-Type: application/json` [S2].
- **Struktura żądania:** `{"method": "<nazwa>", "params": { ... }}` [S2].
  - `[WERYFIKACJA: W-SE-11]` SMSEagle w przykładach dokumentacji pomija standardowe pola JSON-RPC 2.0 (`"jsonrpc": "2.0"`, `"id": 1`). Warto potwierdzić, czy urządzenie odsyła `id` gdy klient je przekaże (kluczowe dla ogólnych bibliotek JSON-RPC) i czy zawsze odpowiada HTTP `200 OK`.
- **Metoda `sms.send_sms` [S2]:**
  - Parametry w `params`: `access_token` (lub `login`+`pass`), `to`, `message`, `date`, `highpriority`, `unicode`, `flash`, `message_type`, `modem_no`, `responsetype` (`simple` domyślnie lub `extended`).
  - Odpowiedź `simple`: `{"result": "OK; ID=297"}`.
  - Odpowiedź `extended`: `{"result": {"message_id": "297", "status": "ok"}}`.
  - Błąd (zwracany w polu `result`!): `{"result": "Invalid access token"}`, `{"result": "Invalid login or password"}`, `{"result": "Wrong parameters"}` [S2].
- **Metoda `sms.read_sms` [S2, S13]:**
  - Parametry w `params`: `access_token` (lub `login`+`pass`), `folder` (`inbox`, `outbox`, `sentitems`), `idfrom`, `idto`, `from`, `to`, `datefrom`, `dateto`, `limit`, `unread`, `responsetype`.
  - Odpowiedź: `{"result": [ { "ID": "456", "SenderID": "smseagle1", "DestinationNumber": "+48123456789", "TextDecoded": "test", "Status": "DeliveryOK", "InsertIntoDB": "2018-06-07 11:29:43", "SendingDateTime": "2018-06-07 11:29:56", "DeliveryDateTime": "2018-06-07 11:30:05" } ] }` [S13]. (Dla `inbox`: `SenderNumber`, `ReceivingDateTime` zamiast `DestinationNumber`/`SendingDateTime`).

### 2.4 Webhook przychodzący SMSEagle (Callback URL / Webhooks)

W SMSEagle przekazywanie przychodzących SMS-ów realizują dwa mechanizmy [S14, S15]:
1. **Callback URL plugin (klasyczny):** `HTTP GET` (query string) lub `HTTP POST` (`application/x-www-form-urlencoded`) z parametrami:
   - `sender` — numer nadawcy (np. `+48500000101` lub bez `+`),
   - `timestamp` — data/czas odbioru w formacie `YYYYmmddHHiiss` (np. `20261202143000`),
   - `text` — treść SMS,
   - `msgid` — numeryczne ID wiadomości w SMSEagle,
   - `modemno` lub `modem_no` — numer modemu (w dokumentacji spotykane są oba warianty pisowni `[WERYFIKACJA: W-SE-12]`),
   - `oid` — opcjonalny identyfikator korelacji,
   - `apikey` — opcjonalny klucz API (pomijany, gdy nie skonfigurowano).
2. **Automation > Webhooks (nowsze firmware):** obsługuje `POST` w formacie `form-data` lub `json` [S15]. Dokładna struktura kluczy JSON (płaski obiekt vs zagnieżdżony z polem `event`) nie jest opublikowana wprost na stronie publicznej (`[WERYFIKACJA: W-SE-12]`).
3. **Oczekiwana odpowiedź i ponowienia:** serwer odbiorcy musi zwrócić `200 OK`; w przeciwnym razie SMSEagle ponawia dostarczenie cyklicznie do **24 godzin** [S14, S15].

### 2.5 Jak korzystają popularne systemy monitoringu (kontekst C23)

- **Zabbix (`smseagle/smseagle-zabbix-v2`, `media_smseagle.yaml`):** korzysta z **API v2** (`POST /api/v2/messages/sms`) z nagłówkiem `access-token`, wysyłając JSON z tablicą `to` i polem `text` [S16]. Starsze szablony Zabbix używały `/http_api/send_sms` lub `/jsonrpc/sms`.
- **Nagios:** najczęściej proste wywołanie `curl` na `/http_api/send_sms` (GET/POST z `access_token` lub `login`/`pass`) albo na `/api/v2/messages/sms` [S17].
- **PRTG:** powiadomienia HTTP URL (GET z parametrami w query na `/http_api/send_sms?access_token=…&to=…&message=…`) lub skrypt na API v2 [S17].

---

## 3. Wpływ na projekt tikker (wejście do ADR 0006 / C01)

1. **Rozbieżność ścieżek SMSEagle v2 (krytyczne przed C01):**
   - W `api/compat/smseagle-v2.yaml` i `internal/compat/smseagle` głównym endpointem wysyłki powinien być **`POST /api/v2/messages/sms`** (zgodny z Zabbix `media_smseagle.yaml` i oficjalnym OpenAPI SMSEagle), a odczyt folderów pod **`GET /api/v2/messages/{folder}`** (`inbox`, `outbox`, `sent`, `error`).
   - Warto rozważyć w C01 także `POST /api/v2/messages/sms_single_post` (prosty wariant ze stringiem `to`) oraz decyzję, czy wspierać alias `/api/v2/messages/status/{id}` po weryfikacji W-SE-01.
2. **Format błędów a RFC 9457:**
   - `/api/v1` tikkera zwraca RFC 9457 (`application/problem+json`).
   - Warstwa Twilio **musi** zwracać format Twilio (`{"code", "message", "more_info", "status"}` w `application/json`), ponieważ oficjalne SDK (`twilio-python`, `twilio-node`) parsują pola `code` i `message` do wyjątków `TwilioRestException`.
   - Warstwa SMSEagle v1 `/http_api/*` zwraca plain text / XML (w zależności od `responsetype`), a `/jsonrpc/sms` zwraca błędy w `{"result": "<tekst>"}`.
3. **Paginacja:**
   - Wewnętrzna paginacja kursorowa tikkera (`cursor`, `limit`) mapuje się bezpośrednio na `PageToken` + `PageSize` w Twilio oraz `id_from`/`id_to` + `limit` w SMSEagle (przy numerycznym ID z C03).
4. **Długie wiadomości (`split`):**
   - Gdy tikker działa ze strategią `split`, jedno żądanie tworzy N wiadomości. W Twilio `POST .../Messages.json` zwraca **jeden** obiekt Message — ADR 0006 (C01) musi zdecydować, który SID jest zwracany (np. pierwsza część z `num_segments = N`) lub czy dla warstwy compat domyślnie wymuszamy 1:1.
5. **Bezpieczeństwo danych logowania w query string (SMSEagle v1 i v2):**
   - Middleware logowania i audytu w C02 musi bezwzględnie maskować `access_token`, `access-token`, `pass`, `login` w URL przed zapisem do `slog` i `AuditLog`, a akceptacja poświadczeń w query musi być za flagą `allow_query_credentials` (domyślnie `false` zgodnie z zasadą bezpiecznych domyślnych).

---

## 4. Zestawienie punktów `[WERYFIKACJA]`

Wszystkie poniższe punkty nie zostały potwierdzone dosłownie w surowym pliku OpenAPI ani na działającym urządzeniu/koncie i **nie wolno ich zgadywać** bez sprawdzenia podczas prac nad C01/C10/C13/C20/C23:

| ID | API | Punkt do weryfikacji | Jak zweryfikować |
|---|---|---|---|
| **W-TW-01** | Twilio | Czy oficjalne SDK `twilio-python`/`twilio-node` zawsze dodają sufiks `.json` do wszystkich ścieżek Messages API (czy trzeba obsługiwać ścieżki bez `.json`) | Inspekcja kodu SDK w C13 |
| **W-TW-02** | Twilio | Czy dzień miesiąca w polach RFC 2822 (`date_created` itp.) jest zawsze dwucyfrowy z zerem wiodącym (`02` — `time.RFC1123Z`) czy jednocyfrowy dla dni 1–9 (`2`) | Specyfikacja `twilio-oai` / realna odpowiedź Twilio |
| **W-TW-03** | Twilio | Zachowanie przy nieznanych parametrach w `POST .../Messages.json` (ignorowanie z warningiem `20001` vs odrzucenie `400`) — wpływ na SDK wysyłające dodatkowe pola opcjonalne | Test z `twilio-python` i `twilio-node` (C13) |
| **W-TW-04** | Twilio | Kod błędu i status HTTP zwracany w tikkerze przy `DELETE .../Messages/{Sid}.json` dla wiadomości niebędącej w stanie `queued` (w Twilio `DELETE` służy do kasowania ukończonych, a `20009` blokuje usuwanie aktywnych; w tikkerze `DELETE` anuluje `queued`) | Decyzja kontraktowa w ADR 0006 (C01) |
| **W-TW-05** | Twilio | Obsługa filtrów `DateSent<` i `DateSent>` (bez `=`) oraz pełnych znaczników ISO 8601 (`YYYY-MM-DDTHH:MM:SSZ`) — dokładny format zapytań generowanych przez `date_sent_before` / `date_sent_after` w `twilio-python`/`twilio-node` | Inspekcja i testy SDK w C13 |
| **W-TW-06** | Twilio | Wartości pól `start` i `end` w odpowiedzi `GET .../Messages.json`, gdy strona jest pusta (`messages: []`) | Test / specyfikacja `twilio-oai` |
| **W-TW-07** | Twilio | Dokładny kod Twilio zwracany przy `403 Forbidden` (brak zakresu tokenu) vs `401 Unauthorized` (`20003` dla obu czy osobny kod) | Dokumentacja Twilio Error Dictionary / `twilio-oai` |
| **W-TW-08** | Twilio | Podpis `X-Twilio-Signature` przy wielokrotnych parametrach query lub zakodowanych znakach specjalnych w URL (porównanie kolejności parametrów query z walidatorem `RequestValidator` w `twilio-python` i `twilio-node`) | Test krzyżowy z `RequestValidator` z obu SDK (C11, C13) |
| **W-TW-09** | Twilio | Czy `StatusCallback` wysyła opcjonalne pole `ErrorMessage` obok `ErrorCode` na statusie `failed`, czy wyłącznie `ErrorCode` | Dokumentacja Twilio StatusCallback / realny zrzut |
| **W-SE-01** | SMSEagle v2 | Pełna lista ścieżek `/api/v2/messages/*` (w szczególności: potwierdzenie braku `/api/v2/messages/send_sms` i `/api/v2/messages/get_message`, rozróżnienie `GET /api/v2/messages/{folder}` vs `GET /api/v2/messages/sms/{folder}`, oraz dokładna ścieżka pobrania statusu pojedynczego ID: `/api/v2/messages/status/{id}` vs `/api/v2/messages/sms/{id}`) | Pobranie pliku OpenAPI 3.0 z SMSEagle (`/docs/apiv2` lub `smseagle.eu/api/`) przed C01 |
| **W-SE-02** | SMSEagle v2 | Dokładna nazwa parametru tokenu w query (`access-token` vs `access_token`), w ciele JSON oraz czy obsługiwany jest nagłówek `Authorization: Bearer` | Plik OpenAPI 3.0 SMSEagle v2 |
| **W-SE-03** | SMSEagle v2 | Kod HTTP przy sukcesie `POST /api/v2/messages/sms` (`200 OK` vs `201 Created`) oraz pełny zestaw pól elementu tablicy odpowiedzi (czy zawiera `modem_no`, `oid`) | Plik OpenAPI 3.0 SMSEagle v2 + `media_smseagle.yaml` |
| **W-SE-04** | SMSEagle v2 | Czy `GET /api/v2/messages/{folder}` obsługuje parametr `offset`, czy stronicowanie odbywa się wyłącznie przez `id_from`/`id_to` + `limit` | Plik OpenAPI 3.0 SMSEagle v2 |
| **W-SE-05** | SMSEagle v2 | Dokładne nazwy i wielkość liter pól zwracanych przez `GET /api/v2/messages/{folder}` dla `inbox`, `outbox`, `sent`, `error` (`ID` vs `id`, `SenderNumber`/`DestinationNumber` vs `Number`, format dat ISO 8601 vs `YYYY-MM-DD HH:MM:SS`, wartości `Status`) | Plik OpenAPI 3.0 SMSEagle v2 / zrzut z urządzenia |
| **W-SE-06** | SMSEagle v2 | Dokładny schemat JSON odpowiedzi błędu (`400`, `401`, `403`, `404`, `422`, `500`) w API v2 (`message` vs `detail` vs `status`/`code`/`message`) | Plik OpenAPI 3.0 SMSEagle v2 + test z `media_smseagle.yaml` |
| **W-SE-07** | SMSEagle v1 | Czy `/http_api/send_sms` przyjmuje dosłowną wartość `responsetype=json`, czy JSON zwracany jest wyłącznie przez `responsetype=extended` (w `http_api` i `jsonrpc`) | Dokumentacja PDF API v1 / test z rzeczywistym SMSEagle |
| **W-SE-08** | SMSEagle v1 | Kod HTTP zwracany przez `/http_api/*` przy błędach uwierzytelniania i walidacji (czy zawsze `200 OK` z treścią błędu, jak w klasycznych bramkach PHP, czy `401`/`400`) | Test integracyjny z pluginami Nagios/PRTG (C23) / urządzenie |
| **W-SE-09** | SMSEagle v1 | Format odpowiedzi tekstowej i XML dla `send_sms` z wieloma numerami w parametrze `to` (po przecinku): osobne linie `OK; ID=...` czy jedna linia z wieloma ID | Dokumentacja API v1 / urządzenie |
| **W-SE-10** | SMSEagle v1 | Dokładny format tekstowy i XML pojedynczego rekordu z `/http_api/read_sms` | Dokumentacja API v1 / urządzenie |
| **W-SE-11** | SMSEagle v1 | Zachowanie `/jsonrpc/sms` względem JSON-RPC 2.0: czy odsyła `"id"` i `"jsonrpc": "2.0"`, jeśli klient je wyśle, oraz czy błędy zawsze idą w `{"result": "..."}` z HTTP `200` | Test / dokumentacja API v1 |
| **W-SE-12** | SMSEagle webhook | Pisownia parametru modemu w Callback URL (`modemno` vs `modem_no`) oraz dokładny schemat JSON nowego modułu `Automation > Webhooks` (v2) | Dokumentacja Webhooks SMSEagle / zrzut z urządzenia |

---

## 5. Spis fikstur w `testdata/compat/`

| Plik | Opis | Status weryfikacji |
|---|---|---|
| `testdata/compat/twilio/message_create_queued.json` | Odpowiedź `201 Created` na `POST .../Messages.json` (`status: queued`, `date_sent: null`) | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/message_sent.json` | Odpowiedź `200 OK` na `GET .../Messages/{Sid}.json` (`status: sent`) | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/message_failed.json` | Zasób Message w stanie `failed` z `error_code: 30008` | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/messages_list_page0.json` | Stronicowana odpowiedź `GET .../Messages.json?PageSize=2&Page=0` z `PageToken` | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/error_auth_20003.json` | Błąd `401` (`code: 20003`) | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/error_invalid_to_21211.json` | Błąd `400` (`code: 21211`) | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/error_not_found_20404.json` | Błąd `404` (`code: 20404`) | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/error_rate_limit_20429.json` | Błąd `429` (`code: 20429`) | Potwierdzone (dokumentacja Twilio) |
| `testdata/compat/twilio/signature_official_vector.json` | Oficjalny wektor testowy HMAC-SHA1 z `twilio-php` (`RequestValidatorTest.php`) | Potwierdzone i zweryfikowane obliczeniowo |
| `testdata/compat/twilio/webhook_inbound_sms.json` | Parametry formularza webhooka przychodzącego SMS + wyliczony `X-Twilio-Signature` | Potwierdzone (dokumentacja Twilio + wektor wyliczony) |
| `testdata/compat/twilio/webhook_status_callback.json` | Parametry formularza `StatusCallback` (`sent` i `failed` z `ErrorCode`) + `X-Twilio-Signature` | Potwierdzone (por. W-TW-09 dla `ErrorMessage`) |
| `testdata/compat/smseagle/v2_send_sms_request.json` | Żądanie `POST /api/v2/messages/sms` | Potwierdzone (dokumentacja SMSEagle v2) |
| `testdata/compat/smseagle/v2_send_sms_response.json` | Odpowiedź `200 OK` (tablica JSON) na `POST /api/v2/messages/sms` | Potwierdzone (por. W-SE-03) |
| `testdata/compat/smseagle/v2_inbox_response.json` | Odpowiedź `GET /api/v2/messages/inbox` (schemat kolumn SMSEagle) | Częściowo potwierdzone (por. W-SE-05) |
| `testdata/compat/smseagle/v2_error_400.json` | Przykładowy błąd `400 Bad Request` API v2 | **[WERYFIKACJA: W-SE-06]** |
| `testdata/compat/smseagle/v2_error_401.json` | Przykładowy błąd `401 Unauthorized` API v2 | **[WERYFIKACJA: W-SE-06]** |
| `testdata/compat/smseagle/v1_send_sms_response.txt` | Odpowiedź tekstowa `OK; ID=297` | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/v1_send_sms_response.xml` | Odpowiedź XML sukcesu `/http_api/send_sms` | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/v1_send_sms_error.xml` | Odpowiedź XML błędu `/http_api/send_sms` | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/v1_jsonrpc_send_request.json` | Żądanie `POST /jsonrpc/sms` (`sms.send_sms`) | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/v1_jsonrpc_send_response_simple.json` | Odpowiedź `simple` JSON-RPC (`OK; ID=297`) | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/v1_jsonrpc_send_response_extended.json` | Odpowiedź `extended` JSON-RPC (`message_id`, `status`) | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/v1_jsonrpc_read_response.json` | Odpowiedź `sms.read_sms` (`sentitems`) | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/v1_jsonrpc_error_auth.json` | Błąd uwierzytelniania JSON-RPC (`Invalid access token`) | Potwierdzone (dokumentacja SMSEagle v1) |
| `testdata/compat/smseagle/webhook_inbound_callback.json` | Parametry przychodzącego SMS (Callback URL / Webhook) | Częściowo potwierdzone (por. W-SE-12) |

---

## 6. Źródła

### Twilio
- **[T1]** Twilio Docs — Message Resource (Create, Properties): `https://www.twilio.com/docs/messaging/api/message-resource`
- **[T2]** Twilio Docs — Programmable Messaging API Reference: `https://www.twilio.com/docs/messaging/api`
- **[T3]** Twilio Docs — REST API Authentication & Error 20003: `https://www.twilio.com/docs/api/errors/20003`
- **[T4]** Twilio Docs — Create a Message Resource (parametry `ValidityPeriod`, `MaxPrice`, `ProvideFeedback`, `Attempt`, `MediaUrl`, `ContentSid`): `https://www.twilio.com/docs/messaging/api/message-resource#create-a-message-resource`
- **[T5]** Twilio Docs — Message Resource JSON Examples (`num_media`, `num_segments`, `price`, `subresource_uris`, `uri`): `https://www.twilio.com/docs/messaging/api/message-resource#fetch-a-message-resource`
- **[T6]** Twilio Docs — Error and Warning Dictionary (`12100`, `20001`, `20003`, `20404`, `20429`, `21211`, `21602`, `21603`, `21604`, `21606`, `21617`, `30001`, `30008`): `https://www.twilio.com/docs/api/errors`
- **[T7]** Twilio Docs — Detailed Statuses for Outbound/Inbound Messages: `https://www.twilio.com/docs/messaging/guides/track-outbound-message-status`
- **[T8]** Twilio Docs — Read Multiple Message Resources (`DateSent`, `To`, `From`), Delete a Message Resource (`204`, Error `20009`): `https://www.twilio.com/docs/messaging/api/message-resource#read-multiple-message-resources`, `https://www.twilio.com/docs/api/errors/20009`
- **[T9]** Twilio Docs — REST API Paging Information (`PageSize`, `Page`, `PageToken`, `next_page_uri`, `previous_page_uri`, `first_page_uri`, `start`, `end`, `uri`): `https://www.twilio.com/docs/usage/twilios-response#response-formats-list-paging-information`
- **[T10]** Twilio Docs — Error `11200`, `17581`, `17585`: `https://www.twilio.com/docs/api/errors/11200`
- **[T11]** Twilio Docs — Webhooks Security (`X-Twilio-Signature`, HMAC-SHA1, porty, `bodySHA256`): `https://www.twilio.com/docs/usage/webhooks/webhooks-security`
- **[T12]** Twilio Official SDK (`twilio/twilio-php`) — `RequestValidatorTest.php` (oficjalny wektor testowy HMAC-SHA1): `https://github.com/twilio/twilio-php`
- **[T13]** Twilio Docs — Webhook Request Parameters for Incoming Messages: `https://www.twilio.com/docs/messaging/guides/webhook-request`
- **[T14]** Twilio Docs — Outbound Message Status in Status Callbacks (`MessageStatus`, `SmsStatus`, `ErrorCode`): `https://www.twilio.com/docs/messaging/guides/track-outbound-message-status`
- **[T15]** Twilio Docs — Webhooks Connection Overrides, Timeouts & Expected Responses (`200`/`204`, timeout 15 s, retry): `https://www.twilio.com/docs/usage/webhooks/webhooks-connection-overrides`

### SMSEagle
- **[S1]** SMSEagle — API v2 Overview (OpenAPI 3.0): `https://www.smseagle.eu/api/`
- **[S2]** SMSEagle — API v1 Documentation (HTTP API & JSON-RPC `/jsonrpc/sms`): `https://www.smseagle.eu/docs/apiv1/`
- **[S3]** SMSEagle — API v2 Send SMS (`POST /api/v2/messages/sms`, `access-token`): `https://www.smseagle.eu/api/`
- **[S4]** SMSEagle — API v2 Read Messages (`GET /api/v2/messages/{folder}`, parametry `id_from`, `id_to`, `limit`, `number`, `date_from`, `date_to`, `unread`, `modem_no`): `https://www.smseagle.eu/api/`
- **[S5]** SMSEagle — API v2 Send SMS Response Example (`[{"status":"queued","message":"OK","number":...,"id":...}]`): `https://www.smseagle.eu/api/`
- **[S6]** SMSEagle — API v2 SMS Payload Parameters (`to`, `text`, `encoding`, `priority`/`highpriority`, `validity`, `modem_no`, `test`, `date`, `flash`, `oid`): `https://www.smseagle.eu/api/`
- **[S7]** SMSEagle — Release Notes / API v2 (`sms_single_post` od v6.01): `https://www.smseagle.eu/`
- **[S8]** SMSEagle — Message Folder Record Schema (Gammu/PostgreSQL columns): `https://www.smseagle.eu/api/`
- **[S9]** SMSEagle — HTTP API v1 `send_sms` (`GET`/`POST`, `access_token`, `login`, `pass`, `to`, `message`, `unicode`, `flash`, `modem_no`, `responsetype`): `https://www.smseagle.eu/docs/apiv1/`
- **[S10]** SMSEagle — HTTP API v1 XML & Text Response Formats (`OK; ID=…`, `<xml><message_id>…`, `<error_text>…`): `https://www.smseagle.eu/docs/apiv1/`
- **[S11]** SMSEagle — HTTP API v1 `responsetype` (`simple`/`extended`): `https://www.smseagle.eu/docs/apiv1/`
- **[S12]** SMSEagle — HTTP API v1 `read_sms` (`folder`, `idfrom`, `idto`, `from`, `to`, `datefrom`, `dateto`, `limit`, `unread`, `responsetype`): `https://www.smseagle.eu/docs/apiv1/`
- **[S13]** SMSEagle — JSON-RPC `sms.read_sms` Response Example (`sentitems`): `https://www.smseagle.eu/docs/apiv1/`
- **[S14]** SMSEagle — Callback URL Plugin Documentation (`sender`, `timestamp`, `text`, `msgid`, `apikey`, retry 24 h): `https://www.smseagle.eu/`
- **[S15]** SMSEagle — Automation > Webhooks Documentation (`form-data` / `json`, `200 OK`, retry 24 h): `https://www.smseagle.eu/`
- **[S16]** SMSEagle Official Zabbix Integration (`smseagle/smseagle-zabbix-v2`, `media_smseagle.yaml`): `https://github.com/smseagle/smseagle-zabbix-v2`
- **[S17]** SMSEagle Monitoring Integrations (Zabbix, Nagios, PRTG): `https://www.smseagle.eu/`
