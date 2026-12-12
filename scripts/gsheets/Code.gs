/** @OnlyCurrentDoc */

const SHEET_SETTINGS = 'Настройки';
const SHEET_TRANSACTIONS = 'Транзакции';
const SHEET_BUDGETS = 'Бюджеты';
const SHEET_REPORT = 'Отчёт';

const TOKEN_KEY = 'FINANCE_TRACKER_TOKEN';
const AUTO_SEND_HANDLER = 'autoSend';
const REPORT_TABLE_ROW = 4;
const AUTH_MESSAGE = 'Войдите заново: Finance Tracker → Войти';

// Как отправлять строки каждого листа. Бюджет — upsert, поэтому при авто-отправке его можно
// отправлять повторно после любой правки. Транзакцию повторно отправлять нельзя: появится дубль.
const SEND_SPECS = {
  [SHEET_TRANSACTIONS]: { statusCol: 5, required: [0, 1, 2], resend: false, send: sendTransaction_ },
  [SHEET_BUDGETS]: { statusCol: 3, required: [0, 1], resend: true, send: sendBudget_ },
};

class AuthError extends Error {
  constructor() {
    super(AUTH_MESSAGE);
    this.name = 'AuthError';
  }
}

function onOpen() {
  setupSheets_();
  SpreadsheetApp.getUi()
    .createMenu('Finance Tracker')
    .addItem('Войти', 'login')
    .addSeparator()
    .addItem('Отправить новые транзакции', 'sendTransactions')
    .addItem('Отправить бюджеты', 'sendBudgets')
    .addItem('Загрузить отчёт', 'loadReport')
    .addSeparator()
    .addItem('Включить авто-отправку', 'enableAutoSend')
    .addItem('Выключить авто-отправку', 'disableAutoSend')
    .addToUi();
}

function login() {
  runFromMenu_(() => {
    const { url, email } = settings_();
    if (!url || !email) {
      throw new Error('Заполните API URL и Email на листе «' + SHEET_SETTINGS + '»');
    }
    const html = HtmlService.createHtmlOutput(LOGIN_DIALOG).setWidth(320).setHeight(140);
    SpreadsheetApp.getUi().showModalDialog(html, 'Вход: ' + email);
  });
}

// Вызывается из диалога входа через google.script.run. Пароль никуда не сохраняется.
function submitLogin(password) {
  const { url, email } = settings_();
  const res = request_('post', url + '/api/auth/login', { email, password });
  if (res.code === 401) {
    throw new Error('Неверный email или пароль');
  }
  if (res.code !== 200) {
    throw new Error(errorText_(res));
  }
  PropertiesService.getUserProperties().setProperty(TOKEN_KEY, res.data.token);
  toast_('Вход выполнен: ' + email);
}

function sendTransactions() {
  sendFromMenu_(SHEET_TRANSACTIONS);
}

function sendBudgets() {
  sendFromMenu_(SHEET_BUDGETS);
}

function loadReport() {
  runFromMenu_(() => {
    const sheet = sheet_(SHEET_REPORT);
    const [[from], [to]] = sheet.getRange('B1:B2').getValues();
    if (from === '' || to === '') {
      throw new Error('Укажите период на листе «' + SHEET_REPORT + '»: from в B1, to в B2');
    }

    const query = '?from=' + encodeURIComponent(formatDate_(from)) + '&to=' + encodeURIComponent(formatDate_(to));
    const res = api_(connection_(), 'get', '/api/reports/summary' + query);
    if (res.code !== 200) {
      throw new Error(errorText_(res));
    }
    writeReport_(sheet, res.data);
    toast_('Отчёт за ' + res.data.from + ' — ' + res.data.to + ' загружен');
  });
}

function enableAutoSend() {
  runFromMenu_(() => {
    if (autoSendTriggers_().length === 0) {
      ScriptApp.newTrigger(AUTO_SEND_HANDLER).forSpreadsheet(SpreadsheetApp.getActive()).onEdit().create();
    }
    toast_('Авто-отправка включена: заполненные строки на листах «' + SHEET_TRANSACTIONS + '» и «' +
      SHEET_BUDGETS + '» отправляются сразу');
  });
}

function disableAutoSend() {
  runFromMenu_(() => {
    autoSendTriggers_().forEach((trigger) => ScriptApp.deleteTrigger(trigger));
    toast_('Авто-отправка выключена');
  });
}

// Обработчик устанавливаемого триггера onEdit. Называется не onEdit, иначе он сработал бы
// ещё и как простой триггер, и строка ушла бы дважды.
function autoSend(e) {
  const sheet = e.range.getSheet();
  const spec = SEND_SPECS[sheet.getName()];
  if (!spec || e.range.getColumn() >= spec.statusCol) {
    return;
  }

  withLock_(() => {
    const rows = [];
    for (let row = Math.max(e.range.getRow(), 2); row <= e.range.getLastRow(); row++) {
      const values = sheet.getRange(row, 1, 1, spec.statusCol).getValues()[0];
      const filled = spec.required.every((i) => values[i] !== '');
      const status = String(values[spec.statusCol - 1]);
      if (filled && (spec.resend || !status.startsWith('OK'))) {
        rows.push(row);
      }
    }
    if (rows.length > 0) {
      sendRows_(sheet, spec, rows);
    }
  });
}

function sendFromMenu_(name) {
  runFromMenu_(() => {
    const spec = SEND_SPECS[name];
    const sheet = sheet_(name);
    withLock_(() => {
      const rows = pendingRows_(sheet, spec);
      if (rows.length === 0) {
        toast_('«' + name + '»: новых строк нет');
        return;
      }
      const result = sendRows_(sheet, spec, rows);
      toast_('«' + name + '»: отправлено ' + result.sent + ', с ошибкой ' + result.failed);
      if (result.authFailed) {
        SpreadsheetApp.getUi().alert(AUTH_MESSAGE);
      }
    });
  });
}

// pendingRows_ возвращает номера строк с данными и пустым status. Неполные строки тоже
// отправляются: в status попадёт ошибка проверки от API.
function pendingRows_(sheet, spec) {
  const last = sheet.getLastRow();
  if (last < 2) {
    return [];
  }
  const rows = [];
  sheet.getRange(2, 1, last - 1, spec.statusCol).getValues().forEach((values, i) => {
    const status = values[spec.statusCol - 1];
    const hasData = values.slice(0, spec.statusCol - 1).some((v) => v !== '');
    if (status === '' && hasData) {
      rows.push(i + 2);
    }
  });
  return rows;
}

// sendRows_ отправляет строки по одной и сразу пишет результат в status, чтобы при сбое
// посередине уже отправленные строки не ушли повторно. На 401 останавливается.
function sendRows_(sheet, spec, rows) {
  const result = { sent: 0, failed: 0, authFailed: false };
  let conn = null;
  for (const row of rows) {
    const statusCell = sheet.getRange(row, spec.statusCol);
    try {
      conn = conn || connection_();
      const values = sheet.getRange(row, 1, 1, spec.statusCol - 1).getValues()[0];
      statusCell.setValue(spec.send(conn, values));
      result.sent++;
    } catch (err) {
      statusCell.setValue(err.message);
      result.failed++;
      if (err instanceof AuthError) {
        result.authFailed = true;
        break;
      }
    }
  }
  return result;
}

function sendTransaction_(conn, [date, amount, category, description]) {
  const res = api_(conn, 'post', '/api/transactions', {
    date: formatDate_(date),
    amount: parseAmount_(amount),
    category: String(category).trim(),
    description: String(description).trim(),
  });
  if (res.code !== 201) {
    throw new Error(errorText_(res));
  }
  return 'OK/' + res.data.id;
}

function sendBudget_(conn, [category, limit]) {
  const res = api_(conn, 'post', '/api/budgets', {
    category: String(category).trim(),
    limit: parseAmount_(limit),
  });
  if (res.code !== 201) {
    throw new Error(errorText_(res));
  }
  return 'OK';
}

function writeReport_(sheet, report) {
  const last = sheet.getLastRow();
  if (last >= REPORT_TABLE_ROW) {
    sheet.getRange(REPORT_TABLE_ROW, 1, last - REPORT_TABLE_ROW + 1, 4).clear();
  }

  const rows = [['Категория', 'Потрачено', 'Лимит', 'Использовано, %']];
  report.categories.forEach((c) => {
    rows.push([c.category, c.spent, c.limit === undefined ? '' : c.limit, c.percent === undefined ? '' : c.percent]);
  });
  rows.push(['Итого', report.total, '', '']);

  sheet.getRange(REPORT_TABLE_ROW, 1, rows.length, 4).setValues(rows);
  sheet.getRange(REPORT_TABLE_ROW + 1, 2, rows.length - 1, 3).setNumberFormat('0.00');
  sheet.getRange(REPORT_TABLE_ROW, 1, 1, 4).setFontWeight('bold');
  sheet.getRange(REPORT_TABLE_ROW + rows.length - 1, 1, 1, 4).setFontWeight('bold');
}

// connection_ читает адрес API и токен один раз на всю пачку запросов.
function connection_() {
  const { url } = settings_();
  if (!url) {
    throw new Error('Заполните API URL на листе «' + SHEET_SETTINGS + '»');
  }
  const token = PropertiesService.getUserProperties().getProperty(TOKEN_KEY);
  if (!token) {
    throw new AuthError();
  }
  return { url, token };
}

// api_ вызывает защищённый метод. На 401 токен больше не годится: удаляем его,
// чтобы следующие вызовы сразу просили войти, а не ходили в API.
function api_(conn, method, path, body) {
  const res = request_(method, conn.url + path, body, conn.token);
  if (res.code === 401) {
    PropertiesService.getUserProperties().deleteProperty(TOKEN_KEY);
    throw new AuthError();
  }
  return res;
}

// X-Pinggy-No-Screen отключает страницу-предупреждение Pinggy: без него туннель отвечает
// на запросы Apps Script HTML-страницей вместо ответа Gateway. Другим туннелям заголовок не мешает.
function request_(method, url, body, token) {
  const options = { method, muteHttpExceptions: true, headers: { 'X-Pinggy-No-Screen': 'true' } };
  if (token) {
    options.headers.Authorization = 'Bearer ' + token;
  }
  if (body !== undefined) {
    options.contentType = 'application/json';
    options.payload = JSON.stringify(body);
  }
  const res = UrlFetchApp.fetch(url, options);
  const code = res.getResponseCode();
  const text = res.getContentText();
  const data = parseJSON_(text);
  if (data === null) {
    throw new Error(notJSONText_(code, text));
  }
  return { code, data };
}

// errorText_ достаёт сообщение из единого формата ошибок Gateway.
function errorText_(res) {
  const err = res.data && res.data.error;
  if (!err) {
    return 'Ошибка HTTP ' + res.code;
  }
  if (res.code === 409 && err.code === 'conflict') {
    return 'Превышен бюджет (409): ' + err.message;
  }
  return 'Ошибка ' + res.code + ': ' + err.message;
}

// notJSONText_ описывает ответ, который пришёл не от Gateway: страница туннеля, 502 прокси
// или неверный путь в API URL. Начала тела обычно хватает, чтобы понять, кто ответил.
function notJSONText_(code, text) {
  const start = text.replace(/\s+/g, ' ').trim().slice(0, 150);
  return 'Ответ не JSON (HTTP ' + code + '), проверьте API URL на листе «' + SHEET_SETTINGS + '»: ' +
    (start || 'пустое тело');
}

function parseJSON_(text) {
  try {
    return JSON.parse(text);
  } catch (err) {
    return null;
  }
}

// parseAmount_ принимает число из ячейки или строку с точкой или запятой. Количество знаков
// после запятой проверяет Gateway.
function parseAmount_(value) {
  if (typeof value === 'number') {
    return value;
  }
  const s = String(value).trim().replace(',', '.');
  const amount = Number(s);
  if (s === '' || isNaN(amount)) {
    throw new Error('Сумма должна быть числом');
  }
  return amount;
}

// formatDate_ переводит дату из ячейки в YYYY-MM-DD в часовом поясе таблицы,
// иначе дата может съехать на день.
function formatDate_(value) {
  if (value instanceof Date) {
    return Utilities.formatDate(value, SpreadsheetApp.getActive().getSpreadsheetTimeZone(), 'yyyy-MM-dd');
  }
  return String(value).trim();
}

function settings_() {
  const [[url], [email]] = sheet_(SHEET_SETTINGS).getRange('B1:B2').getValues();
  return { url: String(url).trim().replace(/\/+$/, ''), email: String(email).trim() };
}

function sheet_(name) {
  const sheet = SpreadsheetApp.getActive().getSheetByName(name);
  if (!sheet) {
    throw new Error('Нет листа «' + name + '». Обновите страницу таблицы, листы создадутся заново');
  }
  return sheet;
}

function setupSheets_() {
  const ss = SpreadsheetApp.getActive();

  ensureSheet_(ss, SHEET_SETTINGS, [['API URL', ''], ['Email', '']], (sheet) => {
    sheet.getRange('A1:A2').setFontWeight('bold');
    sheet.setColumnWidth(2, 360);
  });
  ensureSheet_(ss, SHEET_TRANSACTIONS, [['date', 'amount', 'category', 'description', 'status']], (sheet) => {
    sheet.getRange('A2:A').setNumberFormat('yyyy-mm-dd');
    sheet.getRange('B2:B').setNumberFormat('0.00');
    sheet.getRange('E2:E').setNumberFormat('@');
  });
  ensureSheet_(ss, SHEET_BUDGETS, [['category', 'limit', 'status']], (sheet) => {
    sheet.getRange('B2:B').setNumberFormat('0.00');
    sheet.getRange('C2:C').setNumberFormat('@');
  });
  ensureSheet_(ss, SHEET_REPORT, [['from', ''], ['to', '']], (sheet) => {
    sheet.getRange('A1:A2').setFontWeight('bold');
    sheet.getRange('B1:B2').setNumberFormat('yyyy-mm-dd');
  });
}

function ensureSheet_(ss, name, cells, format) {
  if (ss.getSheetByName(name)) {
    return;
  }
  const sheet = ss.insertSheet(name);
  sheet.getRange(1, 1, cells.length, cells[0].length).setValues(cells);
  if (cells.length === 1) {
    sheet.setFrozenRows(1);
    sheet.getRange(1, 1, 1, cells[0].length).setFontWeight('bold');
  }
  format(sheet);
}

function autoSendTriggers_() {
  return ScriptApp.getProjectTriggers().filter((t) => t.getHandlerFunction() === AUTO_SEND_HANDLER);
}

function runFromMenu_(fn) {
  try {
    fn();
  } catch (err) {
    SpreadsheetApp.getUi().alert(err.message);
  }
}

// Ручная отправка и триггер могут сработать одновременно. Без блокировки оба увидят
// пустой status и отправят одну и ту же транзакцию дважды.
function withLock_(fn) {
  const lock = LockService.getDocumentLock();
  lock.waitLock(30000);
  try {
    fn();
  } finally {
    lock.releaseLock();
  }
}

function toast_(message) {
  SpreadsheetApp.getActive().toast(message, 'Finance Tracker');
}

const LOGIN_DIALOG = `
<form id="form" style="font-family: Arial, sans-serif">
  <input id="password" type="password" placeholder="Пароль" autofocus style="width: 100%; padding: 6px">
  <p id="error" style="color: #c00; min-height: 1em"></p>
  <button type="submit">Войти</button>
</form>
<script>
  document.getElementById('form').addEventListener('submit', (e) => {
    e.preventDefault();
    const button = e.target.querySelector('button');
    button.disabled = true;
    google.script.run
      .withSuccessHandler(() => google.script.host.close())
      .withFailureHandler((err) => {
        document.getElementById('error').textContent = err.message;
        button.disabled = false;
      })
      .submitLogin(document.getElementById('password').value);
  });
</script>`;
