---
id: decision-7
title: >-
  Читання буфера обміну на Android 10+ у flyclip.lua через короткий невидимий
  TYPE_ACCESSIBILITY_OVERLAY із віконним фокусом
date: '2026-12-21T13:59:47Z'
status: accepted
---
## Context

<!-- SECTION:CONTEXT:BEGIN -->
Під час живого тестування TASK-5 на реальному Android-пристрої команда «Отримати з ПК» (sf.clipboard.set) працювала з будь-якої точки системи, але команда «Надіслати на ПК» у будь-якому сторонньому застосунку озвучувала «Буфер обміну порожній», хоча текст у системному буфері Android точно був.

Діагностика вихідного коду SandFly (ScriptRuntime.kt, ClipboardHistory.kt, ClipboardHistoryOverlay.kt, ScriptActivation.kt) та перевірки на пристрої виявили точну причину (уточнення припущення з decision-1):
1. Починаючи з Android 10 (API 29+), системний ClipboardService (clipboardAccessAllowed / WindowManagerInternal.isUidFocused) блокує читання ClipboardManager.getPrimaryClip() для всіх фонових процесів — включно з AccessibilityService (SandFlyService), — повертаючи null (або порожній кліп на деяких OEM-прошивках), якщо жодне вікно з UID скрінрідера в цей момент не тримає віконний фокус вводу (windowFocus). На запис у буфер (setPrimaryClip) це обмеження не діє.
2. У SandFly виклик sf.clipboard.get() (ScriptRuntime.kt) звертається до ClipboardManager.primaryClip напряму без захоплення віконного фокуса й без резервного читання ClipboardHistory, тому повертає nil, поки активним є вікно іншої програми (браузера, нотаток, месенджера, домашнього екрана).
3. На власних Activity-екранах налаштувань SandFly виконання команд скриптів заблоковане захистом ScriptActivation.inSandFly («скрипт не запущено на цьому екрані»), натомість поверх відкритого оверлею «Історія буфера обміну» SandFly (TYPE_ACCESSIBILITY_OVERLAY, який бере віконний фокус і не вмикає inSandFly) команда «Надіслати на ПК» одразу успішно читала й передавала буфер на ПК.
<!-- SECTION:CONTEXT:END -->

## Decision

<!-- SECTION:DECISION:BEGIN -->
Реалізувати в sandfly-plugin/flyclip.lua трирівневе читання буфера Android (read_android_clipboard) за допомогою вже наявного дозволу java, без потреби в Shizuku чи ручних діях користувача:
1. Швидкий шлях: спочатку викликати sf.clipboard.get() напряму — це перевіряє наявність дозволу clipboard у SandFly і за 0 мс повертає текст на Android <= 9 або коли вікно/оверлей SandFly уже має фокус.
2. Короткий невидимий фокус-оверлей для Android 10+: якщо sf.clipboard.get() повернув nil або порожній рядок, на головному UI-потоці через Handler(Looper.getMainLooper()):post(java.proxy('java.lang.Runnable', ...)) додати у WindowManager (SandFlyService:getInstance():getSystemService('window')) прозорий View розміром 1x1 піксель типу TYPE_ACCESSIBILITY_OVERLAY (PixelFormat.TRANSLUCENT, alpha = 0, IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS, FLAG_NOT_TOUCHABLE | FLAG_NOT_TOUCH_MODAL, без FLAG_NOT_FOCUSABLE). Спочатку пробувати з FLAG_ALT_FOCUSABLE_IM (щоб не смикати відкриту екранну клавіатуру при overKeyboard = true), а якщо потрібний стандартний фокус — через updateViewLayout скидати FLAG_ALT_FOCUSABLE_IM (як у ClipboardHistoryOverlay). Очікувати фокус неблокуюче через sf.sleep(25) (що звільняє synchronized(state.mainState) і потік скриптів). Щойно sf.clipboard.get() повертає текст, або 2 опитування з підтвердженим hasWindowFocus() фіксують справді порожній буфер, або минає таймаут 450 мс — гарантовано видаляти View через wm:removeView на головному потоці й дочікуватися завершення Runnable перед TCP-запитом.
3. Резерв через ClipboardHistory: лише якщо оверлей не зміг отримати віконний фокус (confirmed_empty == false), брати найновіший запис із io.github.aaron_gh.sandfly.utils.ClipboardHistory:entries(service) через ASCII-місток StandardCharsets.UTF_8 -> android.util.Base64 -> base64_decode (для збереження UTF-8 та емодзі через LuaJava). Якщо ж живий фокус був отриманий і буфер порожній — застарілу історію не відправляти.
<!-- SECTION:DECISION:END -->

## Consequences

<!-- SECTION:CONSEQUENCES:BEGIN -->
Плюси: команда «Надіслати на ПК» працює з будь-якого застосунку на Android 10–16 за ~25–50 мс без Shizuku та без ручного відкриття «Історії буфера обміну». Завдяки IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS оверлей не створює кореневого AccessibilityNodeInfo, тому SandFly не озвучує появу/закриття вікна, не збиває фокус доступності в поточному застосунку й не вмикає inSandFly. Дочікування завершення обох Runnable-проксі дозволяє ScriptProxyGuard штатно вивантажувати onDemand-скрипт через ~2 с після команди (0% витрати батареї у фоні). Набір дозволів плагіна не змінюється (clipboard, speech, java).
Обмеження: плагін покладається на публічний SandFlyService.getInstance() для отримання Context сервісу при створенні TYPE_ACCESSIBILITY_OVERLAY (загорнуто в pcall із безпечним fallback).
<!-- SECTION:CONSEQUENCES:END -->

## Alternatives

<!-- SECTION:ALTERNATIVES:BEGIN -->
1. Вимагати встановлення й запуску Shizuku (ShizukuClipboard) для фонового перехоплення копіювань — відхилено, бо різко ускладнює перше налаштування для звичайних користувачів.
2. Просити користувача щоразу відкривати «Історію буфера обміну» SandFly перед відправкою тексту на ПК — відхилено як незручний ручний обхідний шлях.
3. Завжди читати лише ClipboardHistory.entries(service) без тимчасового оверлею — відхилено, бо без Shizuku тексти, скопійовані кнопкою «Копіювати» в інших програмах, туди не потрапляють, а при справді порожньому системному буфері на ПК відправлявся б старий запис з історії.
<!-- SECTION:ALTERNATIVES:END -->

