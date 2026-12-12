// Oberfläche des Plugins "linux" als Web Component <ferrumtix-linux>. FerrumNix hängt das
// Element in seine Seite /x/linux/... und setzt:
//   el.ferrumnix  Bausteine des Kerns (get, post, api, confirm, ask, navigate, errorText, lang)
//   el.path       Unterpfad: "" Liste, "add" neues Gerät, "hosts/<id>" Gerät, "hosts/<id>/edit"
// Ohne Shadow DOM, damit Farben und Knöpfe von FerrumNix gelten; eigene Regeln tragen den
// Elementnamen als Präfix.

const T = {
  en: {
    add: 'Add server', refreshAll: 'Check all', none: 'No servers yet. Add the first one.',
    back: 'All servers', check: 'Check now', refresh: 'Search for updates', upgrade: 'Install updates', reboot: 'Restart',
    edit: 'Edit', remove: 'Remove', save: 'Save', cancel: 'Cancel',
    name: 'Name', address: 'Address', port: 'Port', user: 'User', auth: 'Sign in with', authKey: 'SSH key', authPassword: 'Password',
    password: 'Password', passwordKeep: 'Leave empty to keep the stored password',
    scan: 'Check host key', fingerprint: 'Fingerprint of the server', fpConfirm: 'The fingerprint matches the server',
    fpHint: 'Compare it with the output of "ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub" on the server.',
    keyTitle: 'SSH key of FerrumNix', keyCopy: 'Copy',
    keyHint: 'Add this line to ~/.ssh/authorized_keys of the user on the server.',
    keyMissing: 'There is no SSH key yet. Create it under Settings, Plugins, Linux servers, Details, SSH key.',
    sudoHint: 'Updates and restart need sudo without a password for this user, for example a file in /etc/sudoers.d with: {user} ALL=(root) NOPASSWD: ALL. With password sign-in the password is used for sudo.',
    freeOf: '{free} free of {total}',
    confirmFirst: 'Please compare the fingerprint of the server below, tick the box and save again. The host key identifies the server, it is needed with password sign-in too.',
    os: 'System', kernel: 'Kernel', uptime: 'Up', load: 'Load', memory: 'Memory', swap: 'Swap', disks: 'Disks',
    updates: 'Updates', security: '{n} security', noUpdates: 'Up to date', rebootNeeded: 'Restart needed', failed: 'Failed services',
    checked: 'Checked {when}', never: 'Not checked yet', offline: 'Not reachable', since: 'last seen {when}',
    days: '{n} d', hours: '{n} h', minutes: '{n} min',
    confirmUpgrade: 'Install all updates on {name} now?', confirmReboot: 'Restart {name} now? Type the name to confirm.',
    confirmRemove: 'Remove {name}? Its stored credentials are deleted as well.', running: 'Running', done: 'Done', failedRun: 'Failed',
    noSudo: 'sudo without password not available',
    err: {
      host_exists: 'A server with this name exists already.', host_invalid: 'Please check name, address, port and user.',
      host_not_found: 'The server was not found.', connect_failed: 'No connection to the server.', auth_failed: 'Sign-in failed.',
      host_key_changed: 'The host key of the server has changed. If that is expected, edit the server and confirm the new key.',
      host_key_unconfirmed: 'Please check and confirm the host key.', no_credential: 'No SSH key or password stored.',
      timeout: 'The server did not answer in time.', busy: 'An action is already running on this server.', bad_action: 'Not possible for this server.',
      action_failed: 'The action failed, see the output.', probe_failed: 'The check failed.',
    },
  },
  de: {
    add: 'Server hinzufügen', refreshAll: 'Alle prüfen', none: 'Noch keine Server. Füge den ersten hinzu.',
    back: 'Alle Server', check: 'Jetzt prüfen', refresh: 'Updates suchen', upgrade: 'Updates einspielen', reboot: 'Neu starten',
    edit: 'Bearbeiten', remove: 'Entfernen', save: 'Speichern', cancel: 'Abbrechen',
    name: 'Name', address: 'Adresse', port: 'Port', user: 'Benutzer', auth: 'Anmelden mit', authKey: 'SSH-Schlüssel', authPassword: 'Kennwort',
    password: 'Kennwort', passwordKeep: 'Leer lassen, um das gespeicherte Kennwort zu behalten',
    scan: 'Host-Schlüssel prüfen', fingerprint: 'Fingerabdruck des Servers', fpConfirm: 'Der Fingerabdruck stimmt mit dem Server überein',
    fpHint: 'Vergleiche ihn mit der Ausgabe von "ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub" auf dem Server.',
    keyTitle: 'SSH-Schlüssel von FerrumNix', keyCopy: 'Kopieren',
    keyHint: 'Trage diese Zeile beim Benutzer auf dem Server in ~/.ssh/authorized_keys ein.',
    keyMissing: 'Es gibt noch keinen SSH-Schlüssel. Erzeuge ihn unter Einstellungen, Plugins, Linux-Server, Einzelheiten, SSH-Schlüssel.',
    sudoHint: 'Updates und Neustart brauchen sudo ohne Kennwort für diesen Benutzer, etwa eine Datei in /etc/sudoers.d mit: {user} ALL=(root) NOPASSWD: ALL. Bei Anmeldung mit Kennwort wird das Kennwort für sudo verwendet.',
    freeOf: '{free} frei von {total}',
    confirmFirst: 'Bitte vergleiche unten den Fingerabdruck des Servers, setze den Haken und speichere erneut. Der Host-Schlüssel weist den Server aus, er ist auch bei Anmeldung mit Kennwort nötig.',
    os: 'System', kernel: 'Kernel', uptime: 'Läuft seit', load: 'Last', memory: 'Speicher', swap: 'Auslagerung', disks: 'Platten',
    updates: 'Updates', security: '{n} Sicherheit', noUpdates: 'Aktuell', rebootNeeded: 'Neustart nötig', failed: 'Fehlgeschlagene Dienste',
    checked: 'Geprüft {when}', never: 'Noch nicht geprüft', offline: 'Nicht erreichbar', since: 'zuletzt gesehen {when}',
    days: '{n} T', hours: '{n} Std', minutes: '{n} Min',
    confirmUpgrade: 'Alle Updates auf {name} jetzt einspielen?', confirmReboot: '{name} jetzt neu starten? Gib zur Bestätigung den Namen ein.',
    confirmRemove: '{name} entfernen? Die gespeicherten Zugänge werden mit gelöscht.', running: 'Läuft', done: 'Fertig', failedRun: 'Fehlgeschlagen',
    noSudo: 'sudo ohne Kennwort nicht verfügbar',
    err: {
      host_exists: 'Einen Server mit diesem Namen gibt es schon.', host_invalid: 'Bitte prüfe Name, Adresse, Port und Benutzer.',
      host_not_found: 'Der Server wurde nicht gefunden.', connect_failed: 'Keine Verbindung zum Server.', auth_failed: 'Anmeldung fehlgeschlagen.',
      host_key_changed: 'Der Host-Schlüssel des Servers hat sich geändert. Wenn das so sein soll, bearbeite den Server und bestätige den neuen Schlüssel.',
      host_key_unconfirmed: 'Bitte prüfe und bestätige den Host-Schlüssel.', no_credential: 'Kein SSH-Schlüssel oder Kennwort gespeichert.',
      timeout: 'Der Server hat nicht rechtzeitig geantwortet.', busy: 'Auf diesem Server läuft schon eine Aktion.', bad_action: 'Für diesen Server nicht möglich.',
      action_failed: 'Die Aktion ist fehlgeschlagen, siehe Ausgabe.', probe_failed: 'Die Prüfung ist fehlgeschlagen.',
    },
  },
}

const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])

function bytes(n) {
  if (!n) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < u.length - 1) {
    n /= 1024
    i++
  }
  return (n >= 10 || i === 0 ? n.toFixed(0) : n.toFixed(1)) + ' ' + u[i]
}

class FerrumTixLinux extends HTMLElement {
  constructor() {
    super()
    this._path = ''
    this.hosts = null
    this.error = ''
    this.run = null
    this.form = null
    this.key = null
    this.timer = null
  }

  get tr() {
    const lang = String(this.ferrumnix?.lang || 'en').split('-')[0]
    return T[lang] || T.en
  }

  t(key, vars = {}) {
    let s = this.tr[key] ?? T.en[key] ?? key
    for (const [k, v] of Object.entries(vars)) s = s.replaceAll('{' + k + '}', v)
    return s
  }

  errText(err) {
    const code = err?.code || err?.data?.error || ''
    return this.tr.err[code] || T.en.err[code] || this.ferrumnix?.errorText?.(err) || String(err?.message || err)
  }

  set path(p) {
    const next = String(p || '').split('?')[0]
    if (next === this._path && this.hosts) return
    this._path = next
    this.run = null
    this.form = null
    this.error = ''
    this.load()
  }

  get path() {
    return this._path
  }

  connectedCallback() {
    this.load()
    this.timer = setInterval(() => {
      if (!this.form && !document.hidden) this.load(true)
    }, 30000)
  }

  disconnectedCallback() {
    clearInterval(this.timer)
    clearTimeout(this.runTimer)
  }

  async load(quiet = false) {
    if (!this.ferrumnix) return
    try {
      this.hosts = await this.ferrumnix.get('/hosts')
      if (!quiet) this.error = ''
    } catch (err) {
      this.error = this.errText(err)
    }
    const parts = this._path.split('/')
    if ((this._path === 'add' || parts[2] === 'edit') && !this.form) this.openForm(parts[0] === 'hosts' ? this.hostById(parts[1]) : null)
    this.render()
  }

  hostById(id) {
    return (this.hosts || []).find((h) => h.id === id) || null
  }

  go(sub) {
    this.ferrumnix.navigate(sub)
  }

  // --- Darstellung ---

  render() {
    if (this.form) return this.renderForm()
    const parts = this._path.split('/')
    if (parts[0] === 'hosts' && parts[1]) return this.renderHost(this.hostById(parts[1]))
    return this.renderList()
  }

  uptime(sec) {
    if (!sec) return ''
    const d = Math.floor(sec / 86400)
    const h = Math.floor((sec % 86400) / 3600)
    if (d > 0) return this.t('days', { n: d }) + ' ' + this.t('hours', { n: h })
    if (h > 0) return this.t('hours', { n: h })
    return this.t('minutes', { n: Math.max(1, Math.floor(sec / 60)) })
  }

  when(iso) {
    if (!iso) return ''
    const d = new Date(iso)
    return d.toLocaleString(this.ferrumnix?.lang || undefined, { dateStyle: 'short', timeStyle: 'short' })
  }

  bar(used, total) {
    const pct = total > 0 ? Math.round((used * 100) / total) : 0
    const lvl = pct >= 90 ? 'error' : pct >= 75 ? 'warning' : 'ok'
    return `<span class="ftl-bar"><span class="${lvl}" style="width:${pct}%"></span></span><span class="ftl-pct">${pct} %</span>`
  }

  summary(h) {
    const st = h.status || {}
    const p = st.probe
    if (!st.checked) return `<span class="dim">${esc(this.t('never'))}</span>`
    if (!st.online) {
      const why = st.error ? this.tr.err[st.error] || st.error : this.t('offline')
      return `<span class="ftl-err">${esc(why)}</span>${st.lastOnline ? ` <span class="dim">${esc(this.t('since', { when: this.when(st.lastOnline) }))}</span>` : ''}`
    }
    const bits = []
    if (p?.os) bits.push(esc(p.os))
    if (p?.uptimeSec) bits.push(esc(this.t('uptime')) + ' ' + esc(this.uptime(p.uptimeSec)))
    if (p?.load?.length) bits.push(esc(this.t('load')) + ' ' + p.load.map((x) => x.toFixed(2)).join(' '))
    const badges = []
    if (p?.updates > 0) badges.push(`<span class="ftl-badge warn">${esc(this.t('updates'))}: ${p.updates}${p.security ? ' (' + esc(this.t('security', { n: p.security })) + ')' : ''}</span>`)
    if (p?.reboot) badges.push(`<span class="ftl-badge warn">${esc(this.t('rebootNeeded'))}</span>`)
    if (p?.failed?.length) badges.push(`<span class="ftl-badge err">${esc(this.t('failed'))}: ${p.failed.length}</span>`)
    return `<span class="dim">${bits.join(' · ')}</span>${badges.length ? '<span class="ftl-badges">' + badges.join('') + '</span>' : ''}`
  }

  renderList() {
    const list = this.hosts || []
    this.innerHTML = `${this.styles()}
      <div class="ftl-bar-top">
        <button class="accent" data-act="add">${esc(this.t('add'))}</button>
      </div>
      ${this.error ? `<p class="error">${esc(this.error)}</p>` : ''}
      ${this.hosts === null ? '' : list.length === 0 ? `<div class="card ftl-empty dim">${esc(this.t('none'))}</div>` : ''}
      <div class="ftl-list">
        ${list
          .map((h) => {
            const p = h.status?.probe
            const mem = p?.memTotal ? `<div class="ftl-row"><span class="ftl-lbl">${esc(this.t('memory'))}</span>${this.bar(p.memTotal - p.memAvail, p.memTotal)}</div>` : ''
            const worst = (p?.disks || []).slice().sort((a, b) => b.used / b.total - a.used / a.total)[0]
            const disk = worst ? `<div class="ftl-row"><span class="ftl-lbl">${esc(worst.mount)}</span>${this.bar(worst.used, worst.total)}</div>` : ''
            return `<a class="card ftl-host" href="/x/linux/hosts/${encodeURIComponent(h.id)}" data-host="${esc(h.id)}">
              <div class="ftl-head"><span class="ftl-dot ${esc(h.level)}"></span><strong>${esc(h.name)}</strong><span class="dim ftl-mono">${esc(h.user)}@${esc(h.address)}${h.port !== 22 ? ':' + h.port : ''}</span></div>
              <div class="ftl-sum">${this.summary(h)}</div>
              ${h.status?.online ? mem + disk : ''}
            </a>`
          })
          .join('')}
      </div>`
    this.querySelector('[data-act="add"]')?.addEventListener('click', () => this.go('add'))
    this.querySelectorAll('[data-host]').forEach((a) =>
      a.addEventListener('click', (e) => {
        e.preventDefault()
        this.go('hosts/' + a.dataset.host)
      }),
    )
  }

  renderHost(h) {
    if (!h) {
      this.innerHTML = `${this.styles()}<p><a href="#" data-act="back">${esc(this.t('back'))}</a></p>${this.hosts ? `<p class="dim">${esc(this.tr.err.host_not_found)}</p>` : ''}`
      this.querySelector('[data-act="back"]')?.addEventListener('click', (e) => (e.preventDefault(), this.go('')))
      return
    }
    const st = h.status || {}
    const p = st.probe
    const facts = []
    if (p) {
      facts.push([this.t('os'), esc(p.os || p.osId || '')])
      facts.push([this.t('kernel'), esc(`${p.kernel} (${p.arch})`)])
      facts.push([this.t('uptime'), esc(this.uptime(p.uptimeSec))])
      facts.push([this.t('load'), esc((p.load || []).map((x) => x.toFixed(2)).join(' ') + (p.cpus ? ` / ${p.cpus} CPU` : ''))])
      if (p.memTotal) facts.push([this.t('memory'), this.bar(p.memTotal - p.memAvail, p.memTotal) + ` <span class="dim">${bytes(p.memTotal - p.memAvail)} / ${bytes(p.memTotal)}</span>`])
      if (p.swapTotal) facts.push([this.t('swap'), this.bar(p.swapTotal - p.swapFree, p.swapTotal)])
      facts.push([this.t('updates'), p.updates > 0 ? `${p.updates}${p.security ? ' (' + esc(this.t('security', { n: p.security })) + ')' : ''}` : esc(this.t('noUpdates'))])
      if (p.reboot) facts.push(['', `<span class="ftl-badge warn">${esc(this.t('rebootNeeded'))}</span>`])
      if (p.failed?.length) facts.push([this.t('failed'), esc(p.failed.join(', '))])
    }
    const disks = (p?.disks || [])
      .map((d) => `<div class="ftl-row"><span class="ftl-lbl ftl-mono">${esc(d.mount)}</span>${this.bar(d.used, d.total)} <span class="dim">${esc(this.t('freeOf', { free: bytes(d.free), total: bytes(d.total) }))}</span></div>`)
      .join('')
    const canAct = st.online && p
    const run = this.run
    this.innerHTML = `${this.styles()}
      <p class="ftl-back"><a href="/x/linux" data-act="back">${esc(this.t('back'))}</a></p>
      <div class="card ftl-detail">
        <div class="ftl-head"><span class="ftl-dot ${esc(h.level)}"></span><strong class="ftl-big">${esc(h.name)}</strong><span class="dim ftl-mono">${esc(h.user)}@${esc(h.address)}:${h.port}</span></div>
        <p class="dim ftl-small">${st.checked ? esc(this.t('checked', { when: this.when(st.checked) })) : esc(this.t('never'))}${!st.online && st.checked ? ' · <span class="ftl-err">' + esc(this.tr.err[st.error] || this.t('offline')) + '</span>' : ''}</p>
        <div class="ftl-actions">
          <button data-act="check">${esc(this.t('check'))}</button>
          <button data-act="refresh" ${canAct ? '' : 'disabled'}>${esc(this.t('refresh'))}</button>
          <button data-act="upgrade" ${canAct ? '' : 'disabled'}>${esc(this.t('upgrade'))}</button>
          <button data-act="reboot" ${canAct ? '' : 'disabled'}>${esc(this.t('reboot'))}</button>
          <span class="ftl-grow"></span>
          <button data-act="edit">${esc(this.t('edit'))}</button>
          <button data-act="remove">${esc(this.t('remove'))}</button>
        </div>
        ${canAct && !p.sudo && h.user !== 'root' && h.auth !== 'password' ? `<p class="dim ftl-small">${esc(this.t('noSudo'))}. ${esc(this.t('sudoHint', { user: h.user }))}</p>` : ''}
        ${this.error ? `<p class="error">${esc(this.error)}</p>` : ''}
        ${run ? `<div class="ftl-run"><div class="ftl-small"><strong>${esc(this.t(run.action))}</strong> · ${esc(run.running ? this.t('running') : run.ok ? this.t('done') : this.t('failedRun'))}${run.error ? ' · ' + esc(this.tr.err[run.error] || run.error) : ''}</div><pre class="ftl-out">${esc(run.output)}</pre></div>` : ''}
        ${facts.length ? `<dl class="ftl-facts">${facts.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${v}</dd>`).join('')}</dl>` : ''}
        ${disks ? `<h3 class="ftl-h3">${esc(this.t('disks'))}</h3>${disks}` : ''}
      </div>`
    const on = (act, fn) => this.querySelector(`[data-act="${act}"]`)?.addEventListener('click', fn)
    on('back', (e) => (e.preventDefault(), this.go('')))
    on('check', () => this.check(h))
    on('refresh', () => this.action(h, 'refresh'))
    on('upgrade', async () => {
      if (await this.ferrumnix.confirm(this.t('confirmUpgrade', { name: h.name }))) this.action(h, 'upgrade')
    })
    on('reboot', async () => {
      const typed = await this.ferrumnix.ask(this.t('confirmReboot', { name: h.name }), '')
      if (typed !== null && typed.trim() === h.name) this.action(h, 'reboot')
    })
    on('edit', () => this.go('hosts/' + h.id + '/edit'))
    on('remove', async () => {
      if (!(await this.ferrumnix.confirm(this.t('confirmRemove', { name: h.name }), { danger: true }))) return
      try {
        await this.ferrumnix.api('DELETE', '/hosts/' + encodeURIComponent(h.id))
        this.go('')
      } catch (err) {
        this.error = this.errText(err)
        this.render()
      }
    })
    const out = this.querySelector('.ftl-out')
    if (out) out.scrollTop = out.scrollHeight
  }

  async check(h) {
    this.error = ''
    this.querySelector('[data-act="check"]')?.setAttribute('disabled', '')
    try {
      await this.ferrumnix.post('/hosts/' + encodeURIComponent(h.id) + '/check')
    } catch (err) {
      this.error = this.errText(err)
    }
    await this.load(true)
  }

  async action(h, action) {
    this.error = ''
    try {
      this.run = await this.ferrumnix.post('/hosts/' + encodeURIComponent(h.id) + '/actions', { action })
      this.render()
      this.pollRun()
    } catch (err) {
      this.error = this.errText(err)
      this.render()
    }
  }

  pollRun() {
    clearTimeout(this.runTimer)
    if (!this.run?.running) return
    this.runTimer = setTimeout(async () => {
      try {
        this.run = await this.ferrumnix.get('/runs/' + this.run.id)
      } catch {
        // Beim Neustart des Plugins geht die Ausgabe verloren; dann einfach aufhören.
        this.run = { ...this.run, running: false }
      }
      if (!this.run.running) await this.load(true)
      else this.render()
      this.pollRun()
    }, 1500)
  }

  // --- Formular ---

  async openForm(h) {
    this.form = h
      ? { id: h.id, name: h.name, address: h.address, port: h.port, user: h.user, auth: h.auth, password: '', hostKey: '', fingerprint: '', confirmed: false, keep: true }
      : { name: '', address: '', port: 22, user: '', auth: 'key', password: '', hostKey: '', fingerprint: '', confirmed: false }
    this.render()
    try {
      this.key = await this.ferrumnix.get('/key')
    } catch {
      this.key = null
    }
    if (this.form) this.render()
  }

  renderForm() {
    const f = this.form
    const keyBox =
      f.auth === 'key'
        ? this.key?.set
          ? `<div class="ftl-key"><div class="ftl-small"><strong>${esc(this.t('keyTitle'))}</strong> <span class="dim ftl-mono">${esc(this.key.fingerprint)}</span></div>
             <textarea class="ftl-mono" rows="3" readonly>${esc(this.key.publicKey)}</textarea>
             <div class="ftl-small dim">${esc(this.t('keyHint'))} <button type="button" data-act="copy">${esc(this.t('keyCopy'))}</button></div></div>`
          : this.key
            ? `<p class="dim ftl-small">${esc(this.t('keyMissing'))}</p>`
            : ''
        : ''
    this.innerHTML = `${this.styles()}
      <form class="card ftl-form">
        ${this.error ? `<p class="error">${esc(this.error)}</p>` : ''}
        <label>${esc(this.t('name'))}<input name="name" value="${esc(f.name)}" maxlength="100" ${f.id ? '' : 'autofocus'} placeholder="nas"></label>
        <div class="ftl-cols">
          <label class="ftl-wide">${esc(this.t('address'))}<input name="address" class="ftl-mono" value="${esc(f.address)}" placeholder="192.168.1.10" autocomplete="off"></label>
          <label>${esc(this.t('port'))}<input name="port" type="number" min="1" max="65535" value="${esc(f.port)}"></label>
        </div>
        <label>${esc(this.t('user'))}<input name="user" class="ftl-mono" value="${esc(f.user)}" autocomplete="off"></label>
        <fieldset class="ftl-auth"><legend>${esc(this.t('auth'))}</legend>
          <label><input type="radio" name="auth" value="key" ${f.auth === 'key' ? 'checked' : ''}> ${esc(this.t('authKey'))}</label>
          <label><input type="radio" name="auth" value="password" ${f.auth === 'password' ? 'checked' : ''}> ${esc(this.t('authPassword'))}</label>
        </fieldset>
        ${f.auth === 'password' ? `<label>${esc(this.t('password'))}<input name="password" type="password" autocomplete="new-password" value="${esc(f.password)}" placeholder="${f.id ? esc(this.t('passwordKeep')) : ''}"></label>` : ''}
        ${keyBox}
        <div class="ftl-scan">
          <button type="button" data-act="scan">${esc(this.t('scan'))}</button>
          ${f.fingerprint ? `<div class="ftl-small"><div>${esc(this.t('fingerprint'))}: <span class="ftl-mono">${esc(f.fingerprint)}</span></div>
            <label class="ftl-check"><input type="checkbox" name="confirmed" ${f.confirmed ? 'checked' : ''}> ${esc(this.t('fpConfirm'))}</label>
            <div class="dim">${esc(this.t('fpHint'))}</div></div>` : ''}
        </div>
        <p class="dim ftl-small">${esc(this.t('sudoHint', { user: f.user || 'user' }))}</p>
        <div class="ftl-actions">
          <button type="button" data-act="cancel">${esc(this.t('cancel'))}</button>
          <button type="submit" class="accent">${esc(this.t('save'))}</button>
        </div>
      </form>`
    const form = this.querySelector('form')
    const sync = () => {
      const d = new FormData(form)
      f.name = d.get('name') || ''
      f.address = d.get('address') || ''
      f.port = Number(d.get('port')) || 22
      f.user = d.get('user') || ''
      f.password = d.get('password') ?? f.password
      f.confirmed = d.get('confirmed') === 'on'
      const auth = d.get('auth') || 'key'
      if (auth !== f.auth) {
        f.auth = auth
        this.render()
      }
    }
    form.addEventListener('change', sync)
    form.addEventListener('submit', (e) => {
      e.preventDefault()
      sync()
      this.save()
    })
    this.querySelector('[data-act="cancel"]').addEventListener('click', () => {
      const id = f.id
      this.form = null
      this.go(id ? 'hosts/' + id : '')
    })
    this.querySelector('[data-act="copy"]')?.addEventListener('click', () => navigator.clipboard?.writeText(this.key.publicKey))
    this.querySelector('[data-act="scan"]').addEventListener('click', async () => {
      sync()
      await this.scanKey()
      this.render()
    })
  }

  // scanKey holt den Host-Schlüssel und zeigt den Fingerabdruck zur Bestätigung.
  async scanKey() {
    const f = this.form
    this.error = ''
    try {
      const res = await this.ferrumnix.post('/scan', { address: f.address, port: f.port })
      f.hostKey = res.hostKey
      f.fingerprint = res.fingerprint
      f.confirmed = false
      f.keep = false
      return true
    } catch (err) {
      this.error = this.errText(err)
      return false
    }
  }

  async save() {
    const f = this.form
    this.error = ''
    if (!f.keep && !f.hostKey) {
      // Noch nicht geprüft: jetzt prüfen und um die Bestätigung bitten.
      if (await this.scanKey()) this.error = this.t('confirmFirst')
      return this.render()
    }
    if (!f.keep && !f.confirmed) {
      this.error = this.t('confirmFirst')
      return this.render()
    }
    const body = { name: f.name, address: f.address, port: f.port, user: f.user, auth: f.auth, hostKey: f.keep ? '' : f.hostKey, password: f.auth === 'password' ? f.password : '' }
    try {
      const res = f.id ? await this.ferrumnix.api('PUT', '/hosts/' + encodeURIComponent(f.id), body) : await this.ferrumnix.post('/hosts', body)
      this.form = null
      this.go('hosts/' + res.id)
    } catch (err) {
      this.error = this.errText(err)
      this.render()
    }
  }

  styles() {
    return `<style>
      ferrumtix-linux { display: block; }
      ferrumtix-linux .ftl-bar-top { display: flex; gap: 8px; margin: 0 0 12px; }
      ferrumtix-linux .ftl-list { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 12px; }
      ferrumtix-linux .ftl-host { display: flex; flex-direction: column; gap: 8px; padding: 14px 16px; color: var(--text); text-decoration: none; }
      ferrumtix-linux .ftl-host:hover { background: var(--surface-2); }
      ferrumtix-linux .ftl-head { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
      ferrumtix-linux .ftl-big { font-size: 1.15rem; }
      ferrumtix-linux .ftl-dot { width: 10px; height: 10px; border-radius: 50%; background: var(--text-dim); flex: none; }
      ferrumtix-linux .ftl-dot.ok { background: #22c55e; }
      ferrumtix-linux .ftl-dot.warning { background: #facc15; }
      ferrumtix-linux .ftl-dot.error { background: #e5484d; }
      ferrumtix-linux .ftl-mono { font-family: var(--mono, ui-monospace, monospace); font-size: 0.85em; }
      ferrumtix-linux .ftl-small { font-size: 0.85rem; }
      ferrumtix-linux .ftl-sum { display: flex; flex-direction: column; gap: 6px; font-size: 0.9rem; }
      ferrumtix-linux .ftl-badges { display: flex; gap: 6px; flex-wrap: wrap; }
      ferrumtix-linux .ftl-badge { font-size: 0.78rem; padding: 2px 8px; border-radius: 999px; background: var(--surface-2); }
      ferrumtix-linux .ftl-badge.warn { color: #facc15; }
      ferrumtix-linux .ftl-badge.err, ferrumtix-linux .ftl-err { color: #e5484d; }
      ferrumtix-linux .ftl-row { display: flex; align-items: center; gap: 8px; font-size: 0.85rem; }
      ferrumtix-linux .ftl-lbl { width: 90px; flex: none; color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      ferrumtix-linux .ftl-bar { flex: 1; height: 6px; border-radius: 3px; background: var(--surface-2); overflow: hidden; min-width: 60px; max-width: 260px; }
      ferrumtix-linux .ftl-bar > span { display: block; height: 100%; background: var(--accent); }
      ferrumtix-linux .ftl-bar > span.warning { background: #facc15; }
      ferrumtix-linux .ftl-bar > span.error { background: #e5484d; }
      ferrumtix-linux .ftl-pct { width: 44px; text-align: right; color: var(--text-dim); }
      ferrumtix-linux .ftl-detail, ferrumtix-linux .ftl-form { padding: 16px 18px; display: flex; flex-direction: column; gap: 10px; max-width: 900px; }
      ferrumtix-linux .ftl-actions { display: flex; gap: 8px; flex-wrap: wrap; align-items: center; }
      ferrumtix-linux .ftl-grow { flex: 1; }
      ferrumtix-linux .ftl-facts { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 6px 0 0; }
      ferrumtix-linux .ftl-facts dt { color: var(--text-dim); }
      ferrumtix-linux .ftl-facts dd { margin: 0; display: flex; align-items: center; gap: 8px; }
      ferrumtix-linux .ftl-h3 { margin: 10px 0 2px; font-size: 0.95rem; }
      ferrumtix-linux .ftl-out { max-height: 360px; overflow: auto; background: #050608; color: #d6d6d6; padding: 10px 12px; border-radius: 8px; font-size: 0.8rem; white-space: pre-wrap; margin: 6px 0 0; }
      ferrumtix-linux .ftl-form label { display: flex; flex-direction: column; gap: 4px; }
      ferrumtix-linux .ftl-form .ftl-check, ferrumtix-linux .ftl-auth label { flex-direction: row; align-items: center; gap: 8px; }
      ferrumtix-linux .ftl-auth { display: flex; gap: 16px; border: none; padding: 0; margin: 0; }
      ferrumtix-linux .ftl-auth legend { color: var(--text-dim); margin-bottom: 4px; }
      ferrumtix-linux .ftl-cols { display: flex; gap: 10px; }
      ferrumtix-linux .ftl-cols .ftl-wide { flex: 1; }
      ferrumtix-linux .ftl-key textarea { width: 100%; box-sizing: border-box; }
      ferrumtix-linux .ftl-scan { display: flex; flex-direction: column; gap: 6px; align-items: flex-start; }
      ferrumtix-linux .ftl-back { margin: 0 0 10px; }
      ferrumtix-linux .ftl-empty { padding: 18px; }
    </style>`
  }
}

if (!customElements.get('ferrumtix-linux')) customElements.define('ferrumtix-linux', FerrumTixLinux)
