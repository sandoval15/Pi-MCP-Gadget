'use strict';

const $ = (id) => document.getElementById(id);

async function api(method, path, body) {
  let response;
  try {
    response = await fetch(path, {
      method,
      headers: body ? { 'Content-Type': 'application/json' } : {},
      body: body && JSON.stringify(body),
    });
  } catch {
    throw new Error('No hay conexión con la Pi. Revisa el cable.');
  }
  const data = await response.json().catch(() => ({}));
  if (response.status === 401) showLogin(true);
  if (!response.ok) throw new Error(data.error || 'La Pi respondió con un error.');
  return data;
}

function element(tag, text, className) {
  const node = document.createElement(tag);
  node.textContent = text;
  if (className) node.className = className;
  return node;
}

// Entrada

function showLogin(configured) {
  $('wifi').hidden = true;
  $('login').hidden = false;
  if ($('network').open) $('network').close();
  $('login-title').textContent = configured ? 'Entrar' : 'Crea una contraseña';
  $('login-help').textContent = configured ? '' : 'La pedirá esta página en cada navegador nuevo. No es la contraseña de la Pi ni la del WiFi.';
  $('login-button').textContent = configured ? 'Entrar' : 'Crear y entrar';
  $('login-password').autocomplete = configured ? 'current-password' : 'new-password';
  $('login-password').focus();
}

$('login-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  $('login-error').textContent = '';
  $('login-button').disabled = true;
  try {
    await api('POST', '/api/session', { password: $('login-password').value });
    $('login-password').value = '';
    showWifi();
  } catch (error) {
    $('login-error').textContent = error.message;
  }
  $('login-button').disabled = false;
});

// WiFi

let savedNames = new Set();

function setStatus(text, failed) {
  $('wifi-status').textContent = text;
  $('wifi-status').className = failed ? 'error' : '';
}

function showWifi() {
  $('login').hidden = true;
  $('wifi').hidden = false;
  loadWifi(false).then(watchJob).catch((error) => setStatus(error.message, true));
}

function signalText(signal) {
  if (signal >= 65) return 'Señal buena';
  return signal >= 40 ? 'Señal regular' : 'Señal débil';
}

function row(name, detail, label, action, disabled) {
  const item = document.createElement('li');
  const text = document.createElement('div');
  text.append(element('span', name, 'name'), element('span', detail, 'muted'));
  item.append(text);
  if (label) {
    const button = element('button', label);
    button.setAttribute('aria-label', `${label}: ${name}`);
    button.disabled = Boolean(disabled);
    button.addEventListener('click', action);
    item.append(button);
  }
  return item;
}

async function loadWifi(scan) {
  const data = await api('GET', scan ? '/api/wifi?scan' : '/api/wifi');
  savedNames = new Set(data.saved.map((profile) => profile.ssid));

  $('networks').replaceChildren(...data.networks.map((network) => {
    const detail = [signalText(network.signal), network.secure ? 'Con contraseña' : 'Abierta'];
    if (network.inUse) return row(network.ssid, ['Conectada', ...detail].join(' · '));
    if (!network.supported) return row(network.ssid, 'Tipo de seguridad no compatible');
    if (savedNames.has(network.ssid)) detail.push('Guardada');
    return row(network.ssid, detail.join(' · '), 'Conectar', () => openNetwork(network));
  }));
  if (!data.networks.length) $('networks').append(element('li', 'No se encontró ninguna red de 2,4 GHz.', 'muted'));

  $('saved').replaceChildren(...data.saved.map((profile) =>
    row(profile.ssid, profile.active ? 'En uso' : 'Guardada', profile.active ? '' : 'Olvidar', () => forget(profile))));
  if (!data.saved.length) $('saved').append(element('li', 'Todavía no hay redes guardadas.', 'muted'));
}

$('scan').addEventListener('click', async () => {
  $('scan').disabled = true;
  $('scan').textContent = 'Buscando…';
  try {
    await loadWifi(true);
    setStatus('');
  } catch (error) {
    setStatus(error.message, true);
  }
  $('scan').disabled = false;
  $('scan').textContent = 'Buscar redes';
});

async function forget(profile) {
  if (!confirm(`¿Olvidar "${profile.ssid}"? La Pi ya no se conectará sola a esa red.`)) return;
  try {
    await api('DELETE', `/api/wifi/${profile.uuid}`);
    setStatus(`Red "${profile.ssid}" olvidada.`);
    await loadWifi(false);
  } catch (error) {
    setStatus(error.message, true);
  }
}

// Diálogo de una red. Sin red, se escribe el nombre a mano.

let selected = null;

function openNetwork(network) {
  setStatus('');
  selected = network;
  const saved = network && savedNames.has(network.ssid);
  $('network-form').reset();
  $('password').type = 'password';
  $('network-error').textContent = '';
  $('network-title').textContent = network ? network.ssid : 'Agregar otra red';
  $('network-name').hidden = Boolean(network);
  $('ssid').required = !network;
  $('network-secret').hidden = Boolean(network && !network.secure);
  $('password').required = Boolean(network && network.secure && !saved);
  $('password-help').textContent = !network ? 'Déjala vacía si la red es abierta.' : saved ? 'Déjala vacía para usar la guardada.' : '';
  $('save').hidden = Boolean(saved);
  $('network').showModal();
}

$('other').addEventListener('click', () => openNetwork(null));
$('cancel').addEventListener('click', () => $('network').close());
$('show').addEventListener('change', () => { $('password').type = $('show').checked ? 'text' : 'password'; });

$('network-form').addEventListener('submit', (event) => {
  event.preventDefault();
  submitNetwork(true);
});
$('save').addEventListener('click', () => {
  if ($('network-form').reportValidity()) submitNetwork(false);
});

async function submitNetwork(connect) {
  const request = {
    ssid: selected ? selected.ssid : $('ssid').value,
    password: $('password').value,
    hidden: !selected,
  };
  $('network-error').textContent = '';
  $('save').disabled = $('connect').disabled = true;
  try {
    await api('POST', connect ? '/api/wifi/connect' : '/api/wifi', request);
    $('network').close();
    if (connect) {
      watchJob();
    } else {
      setStatus(`Red "${request.ssid}" guardada. La Pi se conectará cuando la encuentre.`);
      await loadWifi(false);
    }
  } catch (error) {
    if ($('network').open) $('network-error').textContent = error.message;
    else setStatus(error.message, true);
  }
  $('save').disabled = $('connect').disabled = false;
}

let watching = false;

async function watchJob() {
  if (watching) return;
  watching = true;
  for (;;) {
    let job;
    try {
      ({ job } = await api('GET', '/api/wifi/job'));
    } catch (error) {
      setStatus(error.message, true);
      if ($('wifi').hidden) break;
      await new Promise((resolve) => setTimeout(resolve, 2000));
      continue;
    }
    if (!job) break;
    if (job.running) {
      setStatus(`Conectando a "${job.ssid}"… Puede tardar un minuto.`);
      await new Promise((resolve) => setTimeout(resolve, 1500));
      continue;
    }
    setStatus(job.error ? `No se conectó a "${job.ssid}". ${job.error}` : `Conectada a "${job.ssid}".`, Boolean(job.error));
    await loadWifi(false).catch(() => {});
    break;
  }
  watching = false;
}

api('GET', '/api/session')
  .then((session) => (session.authenticated ? showWifi() : showLogin(session.configured)))
  .catch((error) => { showLogin(true); $('login-error').textContent = error.message; });
