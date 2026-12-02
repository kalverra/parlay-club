# Weather fixtures

| File | Source |
| --- | --- |
| `venues_2026.json` | Every unique venue from the 2026 regular-season scoreboards, weeks 1 through 18 (`GET .../scoreboard?seasontype=2&week={n}&dates=2026`), fetched 2026-11-07. Only repeated events were removed; no fields were edited. |
| `forecast_lumen.json` | Open-Meteo forecast for Lumen Field (`latitude=47.59535&longitude=-122.33164`) across the week 9 kickoff window, `start_hour=2026-11-08T21:00&end_hour=2026-11-08T23:00`, fetched 2026-11-07. Unedited. |
| `forecast_highmark.json` | Open-Meteo forecast for Highmark Stadium (`latitude=42.77303&longitude=-78.79219`) across the week 9 Monday kickoff window, `start_hour=2026-11-10T01:00&end_hour=2026-11-10T03:00`, fetched 2026-11-07. Unedited. |
| `forecast_short_window.json` | Open-Meteo forecast for Lumen Field (`latitude=47.59535&longitude=-122.33164`) over two hours only, `start_hour=2026-11-08T22:00&end_hour=2026-11-08T23:00`, fetched 2026-11-07. Unedited; it proves a short window is an error. |
| `forecast_arrowhead.json` | Open-Meteo archive capture for Arrowhead Stadium, `2026-11-08` (contains `18:00`–`20:00` UTC kickoff window), unedited. |
| `forecast_hard_rock.json` | Open-Meteo archive capture for Hard Rock Stadium, `2026-11-08` (contains `18:00`–`20:00` UTC kickoff window), unedited. |
| `forecast_lincoln_financial.json` | Open-Meteo archive capture for Lincoln Financial Field, `2026-11-08` (contains `18:00`–`20:00` UTC kickoff window), unedited. |
| `forecast_northwest.json` | Open-Meteo archive capture for Northwest Stadium, `2026-11-08` (contains `18:00`–`20:00` UTC kickoff window), unedited. |
| `forecast_bank_of_america.json` | Open-Meteo archive capture for Bank of America Stadium, `2026-11-08` (contains `18:00`–`20:00` UTC kickoff window), unedited. |
| `forecast_sofi.json` | Open-Meteo archive capture for SoFi Stadium, `2026-11-08` (contains `21:00`–`23:00` UTC kickoff window), unedited. |
| `forecast_gillette.json` | Open-Meteo archive capture for Gillette Stadium, `2026-11-08` (contains `21:00`–`23:00` UTC kickoff window), unedited. |
| `forecast_levis.json` | Open-Meteo archive capture for Levi's Stadium, `2026-11-08` (contains `21:00`–`23:00` UTC kickoff window), unedited. |
| `forecast_soldier.json` | Open-Meteo archive capture for Soldier Field, `2026-11-09` (contains `01:00`–`03:00` UTC kickoff window), unedited. |

These archive captures fill every outdoor game in the Week 9 Sunday morning refresh using Open-Meteo's real hourly history. The sandbox registry in `internal/sandbox` is the primary consumer; the weather client tests still use the captured Lumen and Highmark fixtures.
