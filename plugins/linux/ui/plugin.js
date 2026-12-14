// Oberfläche des Plugins "linux" als Web Component <ferrumtix-linux>. FerrumNix hängt das
// Element in seine Seite /x/linux/... und setzt:
//   el.ferrumnix  Bausteine des Kerns (get, post, api, confirm, ask, navigate, errorText, lang)
//   el.path       Unterpfad: "" Liste, "add" neues Gerät, "updates" mehrere aktualisieren, "hosts/<id>" Gerät, "hosts/<id>/edit",
//                 "hosts/<id>/<bereich>" (updates, history, alerts, hardware, processes, services, docker, proxmox, dsm, terminal, tile),
//                 "hosts/<id>/<bereich>/<unterbereich>" (views), der erste ohne Unterpfad,
//                 "hosts/<id>/terminal/docker/<name>" und "hosts/<id>/terminal/lxc/<nummer>"
// Die Bereiche docker, proxmox und dsm erscheinen nur, wenn die Abfrage sie auf dem Gerät findet.
// Ohne Shadow DOM, damit Farben und Knöpfe von FerrumNix gelten; eigene Regeln tragen den
// Elementnamen als Präfix.

const T = {
  en: {
    add: 'Add server', refreshAll: 'Check all', none: 'No servers yet. Add the first one.',
    back: 'All servers', check: 'Check now', refresh: 'Search for updates', upgrade: 'Install updates', reboot: 'Restart', shutdown: 'Shut down',
    edit: 'Edit', remove: 'Remove', save: 'Save', cancel: 'Cancel',
    name: 'Name', address: 'Address', port: 'Port', user: 'User', auth: 'Sign in with', authKey: 'SSH key', authPassword: 'Password',
    password: 'Password', passwordKeep: 'Leave empty to keep the stored password',
    scan: 'Check host key', fingerprint: 'Fingerprint of the server', fpConfirm: 'The fingerprint matches the server',
    fpHint: 'Compare it with the output of "ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub" on the server.',
    keyTitle: 'SSH key of FerrumNix', keyCopy: 'Copy',
    keyHint: 'Add this line to ~/.ssh/authorized_keys of the user on the server.',
    keyMissing: 'There is no SSH key yet. Create it under Settings, Plugins, FerrumTix, Details, SSH key.',
    sudoHint: 'Updates and restart need sudo without a password for this user, for example a file in /etc/sudoers.d with: {user} ALL=(root) NOPASSWD: ALL. With password sign-in the password is used for sudo.',
    freeOf: '{free} free of {total}',
    confirmFirst: 'Please compare the fingerprint of the server below, tick the box and save again. The host key identifies the server, it is needed with password sign-in too.',
    os: 'System', kernel: 'Kernel', uptime: 'Up', load: 'Load', memory: 'Memory', swap: 'Swap', disks: 'Disks',
    updates: 'Updates', security: '{n} security', noUpdates: 'Up to date', rebootNeeded: 'Restart needed', failed: 'Failed services',
    checked: 'Checked {when}', never: 'Not checked yet', offline: 'Not reachable', since: 'last seen {when}',
    days: '{n} d', hours: '{n} h', minutes: '{n} min',
    confirmUpgrade: 'Install all updates on {name} now?', confirmReboot: 'Restart {name} now?', confirmShutdown: 'Shut down {name} now?', confirmOff: 'The server is off afterwards and has to be switched on at the device itself.', confirmOwn: 'Careful: FerrumNix runs on this server and cannot be reached then.', confirmOwnGuest: 'Careful: FerrumNix runs on {name}, a guest of this server, and cannot be reached then.', confirmGuests: 'Its {n} running guests go down with it.', confirmType: 'Type "{name}" to confirm', wrongName: 'The name did not match, nothing was done.', off: 'shut down here', ownHere: 'FerrumNix runs here',
    confirmRemove: 'Remove {name}? Its stored credentials are deleted as well.', running: 'Running', done: 'Done', failedRun: 'Failed', of: '{n} of {m} running', lost: 'Connection lost. The action goes on, look at the state again in a moment.',
    noSudo: 'sudo without password not available', sudoDenied: 'sudo refused the stored password',
    autoremove: 'Remove unneeded packages', autoremoveN: 'Remove unneeded packages ({n})', confirmAutoremove: 'Remove packages on {name} that are no longer needed?',
    counted: 'updates counted {when}', raid: 'Arrays', raidOk: 'healthy', raidBad: 'degraded ({s})', notTracked: 'reported only, install it in DSM', noData: 'Nothing found.',
    reload: 'Refresh', loading: 'Loading from the server ...',
    hi: { day: 'Day', week: 'Week', month: 'Month', year: 'Year', cpu: 'CPU', mem: 'Memory', swap: 'Swap', load: 'Load', net: 'Network', rx: 'received', tx: 'sent', disks: 'Disks', empty: 'No measurements for this period yet. The server is measured every minute.', stats: 'now {now}, average {avg}, highest {max}', more: '{n} more disks are not shown.' },
    al: { images: 'New Docker images', hint: 'What this server reports to the administrators in the bell and on their devices. Each state reports once, and again only after it has passed.', down: 'Server not reachable, and back again', services: 'Failed services', health: 'Faults of drives, arrays and pools', disk: 'Disk fuller than', cpu: 'CPU busier than', memory: 'Memory fuller than', containers: 'Containers that stop unexpectedly, are not healthy or keep restarting', minutes: 'CPU and memory only after', min: 'minutes', updates: 'New updates', hot: 'Drives that are too hot', hotHdd: 'Hard disks and SATA SSDs from', hotNvme: 'NVMe from', hotMinutes: 'Only after', drives: 'Own limits for single drives', drivesHint: 'Empty means the limit above. Read every 15 minutes; drives that are asleep, or cool and idle, are left alone. Needs sudo and smartctl.', now: 'now {n} °C', off: 'never', all: 'Use these settings for all servers', saved: 'Saved' },
    he: { title: 'Health of the drives', check: 'Check drives now', checked: 'Checked {when}', never: 'Not checked yet. The check needs sudo and runs every few hours.', noSmart: 'smartctl is missing on the server (package smartmontools). Without it there are no values of the drives.', noneFound: 'No drive reports health values (usual for virtual disks).', ok: 'healthy', warning: 'errors found', error: 'self-check failed', standby: 'asleep, not woken', unknown: 'unknown', hours: '{n} hours', wear: '{n} % worn', realloc: '{n} replaced sectors', pending: '{n} pending sectors', uncorr: '{n} unreadable sectors', media: '{n} data errors', poolErr: '{n} errors' },
    up: { title: 'Updates on several servers', open: 'Update several', hint: 'The servers are updated one after the other, Proxmox nodes last. Each one follows its own settings under Updates, for example a snapshot first.', none: 'No server has updates waiting.', install: 'Install on {n} servers', search: 'Search on {n} servers', confirm: 'Install all updates on these servers now?', stop: 'Stop after this server', stopping: 'Stops after this server', auto: 'started automatically', all: 'All', count: '{n} updates', sec: '{n} security', dsm: 'only in DSM',
      st: { waiting: 'waiting', running: 'running', ok: 'done', failed: 'failed', skipped: 'skipped' } },
    pl: { autoTitle: 'Automatic updates', auto: 'Install updates automatically', hint: 'In this time window the plugin installs all waiting updates once and then reports the result. Off by default.', dsm: 'Updates of DSM are only reported. Install them in DSM.', from: 'From', to: 'to', days: 'On these days (none ticked: every day)', reboot: 'Restart afterwards if it is needed', snapTitle: 'Snapshot first', snap: 'Take a Proxmox snapshot before every installation of updates', snapHint: 'For servers that are a guest of one of your Proxmox servers. If the snapshot fails, nothing is installed. Applies to updates by hand as well.', guest: 'This server is the guest', choose: 'Please choose', keep: 'Keep the latest', keep2: 'of these snapshots', noNode: 'None of your servers is a Proxmox node.', guess: 'suggested, the name matches', tz: 'Last automatic run: {when}', saved: 'Saved' },
    tags: 'Tags', tagsHint: 'Separated by commas, for example family, production', confirmSnap: 'A snapshot is taken first.',
    vw: { label: 'Parts of this area', device: 'Device', drives: 'Drives', net: 'Network', cards: 'Cards', programs: 'Programs', units: 'System services', projects: 'Projects', containers: 'Containers', volumes: 'Volumes', images: 'Images', auto: 'Automatic', guests: 'Guests', storage: 'Storage', backups: 'Backups', packages: 'Packages', shares: 'Shared folders', replicas: 'Replication', proxy: 'Reverse proxy' },
    tab: { updates: 'Updates', history: 'History', alerts: 'Alerts', overview: 'Overview', hardware: 'Hardware', processes: 'Processes', services: 'Services', docker: 'Docker', proxmox: 'Proxmox', dsm: 'DSM', terminal: 'Terminal', tile: 'Overview tile' },
    hw: { product: 'Device', board: 'Mainboard', bios: 'BIOS', virt: 'Virtualization', cpu: 'Processor', cores: '{c} cores, {t} threads', memory: 'Memory', disks: 'Disks', nets: 'Network', pci: 'Cards and controllers', temps: 'Temperatures', hdd: 'Hard disk', ssd: 'SSD', nvme: 'NVMe', virtual: 'virtual', down: 'not connected' },
    proc: { total: '{n} processes, the busiest are shown. 100 % CPU is one full core.', byCpu: 'By CPU', byMem: 'By memory', user: 'User', cpu: 'CPU', mem: 'Memory', age: 'Running for', cmd: 'Command' },
    svc: { versions: 'Programs and versions', hint: 'Programs installed on the server itself. What runs in containers is listed under Docker.', unitLog: 'Log, latest lines', unitStatus: 'Status (systemctl status)', unitEmpty: 'No entries. The server may have deleted older ones already.', unitNoRoot: 'Read without sudo: the log may be incomplete.', unitsHint: 'Failed ones first, then the running services. A click shows status and log.', active: 'running', inactive: 'stopped', failed: 'failed' },
    dk: { newImage: 'new image', imgCurrent: 'up to date', imgLocal: 'built here', imgUnknown: 'not compared', noProjects: 'No projects yet.', imgCheck: 'Look for new images', imgChecked: 'Compared with the registries {when}', imgNever: 'Not compared with the registries yet', imgAuth: '{n} images need a sign-in at their registry and cannot be compared.', files: 'Edit files', live: 'Live', liveOn: 'Live, stop',
      fHint: 'Before saving, docker compose checks the new version; the old one stays next to it as a copy (the latest five). Saving alone changes nothing in the running containers, "Apply" does.', fDsm: 'If this is a project of Container Manager, it may keep its own copy of the file. Then change it there.', fNew: 'does not exist yet, created on saving', fSave: 'Check and save', fApply: 'Apply', fSaved: 'Saved', fCopy: 'Saved, the old version is {name}', fClose: 'Close', cApply: 'Recreate the changed containers of {name} now?', cDiscard: 'Discard the unsaved changes?',
      bad: { stopped: 'stopped unexpectedly', unhealthy: 'not healthy', loop: 'keeps restarting' }, own: 'FerrumNix itself', auto: 'automatic', notStarted: 'not started', info: 'Details', sort: 'Sort', byName: 'By name', byCpu: 'By CPU', byMem: 'By memory',
      newProject: 'New project', nHint: 'Creates a folder on the server with a compose.yaml and starts the project. docker compose checks the file first; if it is faulty, nothing is created.', nDsm: 'On Synology DSM the project then appears in Container Manager under Container, but not under Project.', nName: 'Name (lower case letters, digits, - and _)', nDir: 'Folder on the server', nFile: 'compose.yaml', nEnv: 'Variables and passwords (.env, optional)', nCreate: 'Create and start', nAdopt: 'Use the file in this folder', nAdoptHint: 'If the folder already has a compose file, "Use the file in this folder" adds the project to the list without starting it.',
      removeProject: 'Remove', removeTitle: 'Remove the project {name}', removeAsk: 'Containers and networks of the project are removed. The files in the folder stay. What about its volumes, where databases and other data are kept?', keepVolumes: 'Keep the volumes', dropVolumes: 'Delete the volumes too', cWipe: 'Delete all volumes of {name} for good? The data in them cannot be brought back.',
      volumes: 'Volumes', vHint: 'Volumes hold the data of containers. Unused ones are not attached to any container, not even a stopped one. They can still hold data of a project you removed.', vNone: 'No volumes.', vUnused: 'unused', vUsed: 'used by {names}', cVolume: 'Delete the volume {name} for good? Its data cannot be brought back.',
      autoTitle: 'Update automatically', aHint: 'In this time window the plugin looks once for new images and updates the projects you tick, one after the other. You get a message with the result.', aOwn: 'This project contains FerrumNix or FerrumTix. It comes last and waits while FerrumNix is running a backup. FerrumNix is then not reachable for a short time; before every larger change to its database it keeps a copy by itself.', aNone: 'There are no projects on this server.', aLast: 'Last run {when}', ownNote: 'FerrumNix restarts during this update. The result comes as a message in the bell.',
      image: 'Image', created: 'Created', started: 'Started', ended: 'Ended', exit: 'Exit code', oom: 'stopped because memory ran out', restarts: 'Restarts by Docker', policy: 'Restart rule', user: 'User', privileged: 'privileged', memLimit: 'Memory limit', health: 'Health check', mounts: 'Volumes and folders', networks: 'Networks', readOnly: 'read only', noPolicy: 'none', containers: 'Containers', projects: 'Projects (compose)', none: 'No containers.', start: 'Start', stop: 'Stop', restart: 'Restart', remove: 'Remove', logs: 'Log', update: 'Update', prune: 'Remove unused images', images: '{n} images, {r} reclaimable',
      cStop: 'Stop the container {name}?', cRemove: 'Remove the container {name}? Its volumes stay.', cUpdate: 'Fetch new images for {name} and recreate changed containers?', cPStop: 'Stop all containers of {name}?', cPrune: 'Remove all images that no container uses?' },
    tm: { title: 'Terminal on {name}', inDocker: 'in the container {c}', inLxc: 'in the LXC {c}', connecting: 'Connecting ...', open: 'connected', lost: 'Connection lost, trying again ...', ended: 'The session has ended.', endedLost: 'The connection to the server has ended.', taken: 'This session is open in another window now.', again: 'Open again', here: 'Continue here', quit: 'End session', copy: 'Copy', paste: 'Paste', copied: 'Copied', smaller: 'Smaller text', larger: 'Larger text', keys: 'Special keys', button: 'Terminal', toHost: 'Terminal of the server',
      hint: 'When you leave this page, the session keeps running for 10 minutes and continues when you come back. If sudo asks for a password, it is the one of {user} on the server.', cQuit: 'End the session? Programs running in it are ended.', pasteAsk: 'Text to paste',
      proxy: 'No connection to the terminal. If FerrumNix runs behind a reverse proxy, it has to pass on websockets. The chapter FerrumTix of the manual shows how.' },
    px: { guests: 'Virtual machines and containers', storage: 'Storage', backups: 'Latest backups', none: 'No guests on this node.', start: 'Start', shutdown: 'Shut down', stop: 'Power off', reboot: 'Restart', snapshots: 'Snapshots', backup: 'Back up', running: 'running', stopped: 'off', template: 'template',
      newSnap: 'New snapshot', snapName: 'Name of the snapshot (letters, digits, _ and -)', noSnaps: 'No snapshots.', rollback: 'Roll back', del: 'Delete', chooseStorage: 'Where should the backup of {name} go?', noStorage: 'No storage of this node accepts backups.',
      cShutdown: 'Shut down {name}?', cStop: 'Power off {name} at once? Unsaved data in it is lost.', cReboot: 'Restart {name}?', cRollback: 'Roll {name} back to the snapshot {snap}? Everything since then is lost.', cDel: 'Delete the snapshot {snap} of {name}?',
      set: 'Change', clone: 'Clone', name: 'Name', cores: 'CPU cores', perSocket: 'CPU cores per socket ({n} sockets)', coresAll: 'all', memMB: 'Memory in MB', swapMB: 'Swap in MB', onboot: 'Start together with the node', order: 'Place in the start order', orderNone: 'none',
      nodeHas: 'The node has {c} cores and {m} memory.', balloon: 'Of its memory the machine gives back down to {m} when the node runs short.', vmLater: 'For a running virtual machine, cores and memory usually count only after Restart here or after switching it off and on. A restart from inside is not enough.', lxcNow: 'For a container, cores and memory count at once, the name after the next start.', pending: 'Waiting for the next start: {list}', cLower: 'Give {name} less memory while it is running? If it needs more than that, programs in it are ended.',
      cloneId: 'New number', cloneStore: 'Storage for the copy', sameStore: 'the same as the original', linked: 'Linked copy: made at once and small, but it needs the template for good', doClone: 'Clone now', cloneHint: 'The copy gets a new network address (MAC) and does not start by itself. Inside it is the same machine: give it its own name and, if the original has a fixed IP address, its own address before both are running.', cloneRunVM: 'The machine is running. The copy is then in the state as after a power cut; it is cleanest when it is switched off.', cloneRunCT: 'The container is running. The plugin takes a snapshot for the copy and removes it afterwards.' },
    ds: { download: 'Download', encrypted: 'encrypted', recycle: 'recycle bin', used: '{used} used', quota: '{used} of {quota}', onVolume: 'Volume', snapshots: 'Snapshots', newSnap: 'Take a snapshot', snapNote: 'Note for the snapshot (optional)', noSnaps: 'No snapshots.', snapAuto: 'by schedule', snapLocked: 'locked', snapOwn: 'by FerrumTix', del: 'Delete', cDelSnap: 'Delete the snapshot of {when}? This state cannot be brought back afterwards.', delSel: 'Delete selected', cDelSnaps: 'Delete {n} snapshots of {name}? These states cannot be brought back afterwards.', snapReplica: 'needed for replication', sync: 'Transfer now', cSync: 'Take a snapshot of {name} and transfer it to {peer} now?', noPlans: 'No replication is set up.', replFail: 'DSM does not give out the plans in the expected form.', replTo: 'to {peer}', replFrom: 'from {peer}', replLocal: 'another volume of this device', replLun: 'LUN', replNever: 'nothing transferred yet', replLast: 'last {when}, {size}', replFailed: 'failed {when}', replNext: 'next {when}', replBusy: 'transferring', replStart: 'starting', replHint: 'Plans are created and changed in DSM with Snapshot Replication. A transfer can only be started on the device that sends.', snapHint: 'Locked snapshots and those the replication still needs cannot be deleted here. To bring back single files and folders, choose Browse. To roll back the whole shared folder, use Snapshot Replication in DSM.', browse: 'Browse', allSnaps: 'All snapshots', pickAll: 'Select all', picked: '{n} selected', clear: 'Clear selection', restore: 'Restore', restoreName: 'Restored {date}', cRestore: 'Restore {n} selected items from the snapshot of {when}?', cRestoreMore: 'They go into the new folder "{folder}" in the shared folder {name}. Nothing is overwritten. The files get the permissions of the shared folder, even if they were in a folder that fewer people could see.', emptyDir: 'This folder is empty.', cut: 'Only the first {n} entries are shown.', tooMany: 'Too many single items. Select whole folders or restore in several steps.', link: 'link',
      proxy: 'Reverse proxy', proxyNone: 'No rules.', proxyFail: 'DSM does not give out the rules in the expected form. Nothing can be changed here.', newRule: 'New rule', edit: 'Edit', rule: 'Description', from: 'Reachable at', to: 'Forwards to', proto: 'Protocol', host: 'Host name', anyHost: 'any name', port: 'Port', hsts: 'HSTS: browsers only use HTTPS for this name from then on', ws: 'Pass on websockets (terminal, live updates)', timeout: 'Seconds without an answer until it gives up', headers: 'Own headers of this rule stay: {list}', access: 'access profile', accessNote: 'The access profile of this rule stays.', certHint: 'For a new name with HTTPS, choose the certificate in DSM under Control Panel, Security, Certificate, Settings. Until then DSM uses its default certificate.', cRule: 'Delete the rule {name}? The service is then no longer reachable at {from}.', cSelf: 'You are connected through this rule right now. If the new values are wrong, FerrumNix is no longer reachable at this address and you have to correct the rule in DSM. Save anyway?', cSelfDel: 'You are connected through this rule right now. Without it FerrumNix is no longer reachable at this address. Delete anyway?', packages: 'Packages', shares: 'Shared folders', start: 'Start', stop: 'Stop', running: 'running', stopped: 'stopped', update: 'update {v}', newDsm: 'New DSM version: {v}. Install it in DSM itself.', noRoot: 'Shared folders and updates need sudo (a user of the group administrators, signed in with password).', cStop: 'Stop the package {name}?' },
    tl: { hint: 'This server has its own tile in the overview of FerrumNix. Choose what it shows. Where it stands, and whether you see it, you decide under Customize in the overview.', show: 'Show a tile for this server', all: 'Use this selection for all servers', saved: 'Saved',
      f: { containers: 'Running containers (Docker)', images: 'New images (Docker)', cpu: 'CPU', health: 'Faults of drives', uptime: 'Up since', load: 'Load', memory: 'Memory', swap: 'Swap', disk: 'Fullest disk', disks: 'All disks', raid: 'Arrays (RAID, ZFS)', guests: 'Running guests (Proxmox)', updates: 'Updates', reboot: 'Restart needed', failed: 'Failed services', kernel: 'Kernel', address: 'Address', checked: 'Time of the check' } },
    err: {
      snapshot_locked: 'One of the snapshots is locked or needed for replication. Nothing was deleted.', replica_running: 'A transfer of this plan is already running.', replica_not_possible: 'DSM does not allow a transfer for this plan at the moment. Check the plan in Snapshot Replication.', only_links: 'The selection only contains links, and their targets are not part of it.', download_expired: 'The download has expired. Please start it again.', snapshot_gone: 'The snapshot or this folder in it no longer exists.', not_enough_space: 'There is not enough free space on the volume.',
      project_exists: 'There is already a project with this name.', project_files_exist: 'The folder already has a compose file or a .env. Use the file in this folder or choose another one.', project_no_file: 'There is no compose file in this folder.', own_project: 'FerrumNix or FerrumTix run in this project. Stop or remove it directly on the server.', proxy_changed: 'The rule has changed in DSM in the meantime. Reload and open it again.', proxy_taken: 'Another rule already uses this name and port.', proxy_port_in_use: 'Another service already uses this port.', proxy_bad_host: 'DSM does not accept this host name.', dsm_refused: 'DSM refused this or answered differently than expected.',
      file_changed: 'The file has changed on the server in the meantime. Reload it.', file_too_large: 'The file is larger than 256 KB.', file_not_text: 'This is not a text file.', file_denied: 'The file cannot be read or written at this place.', compose_invalid: 'docker compose rejects this version, nothing was saved:', registry_failed: 'registry does not answer', registry_auth: 'sign-in needed',
      terminal_limit: 'Too many terminals are open. End one of them first.', terminal_failed: 'The server does not open a terminal.',
      guest_changed: 'The settings of this guest have changed in the meantime, nothing was saved. Open them again.', guest_too_much: 'The node does not have that many cores or that much memory.',
      updates_invalid: 'Please check the time window and the guest.', snapshot_failed: 'The snapshot failed, nothing was installed. See the output.',
      alerts_invalid: 'Thresholds go from 50 to 100 percent and from 30 to 110 °C, the time from 1 to 240 minutes (drives up to 1440).',
      host_exists: 'A server with this name exists already.', host_invalid: 'Please check name, address, port and user.',
      host_not_found: 'The server was not found.', connect_failed: 'No connection to the server.', auth_failed: 'Sign-in failed.',
      host_key_changed: 'The host key of the server has changed. If that is expected, edit the server and confirm the new key.',
      host_key_unconfirmed: 'Please check and confirm the host key.', no_credential: 'No SSH key or password stored.',
      timeout: 'The server did not answer in time.', busy: 'An action is already running on this server.', bad_action: 'Not possible for this server.',
      action_failed: 'The action failed, see the output.', probe_failed: 'The check failed.', no_sudo: 'This needs sudo, but the user may not use it (or only with a password).',
    },
  },
  de: {
    add: 'Server hinzufügen', refreshAll: 'Alle prüfen', none: 'Noch keine Server. Füge den ersten hinzu.',
    back: 'Alle Server', check: 'Jetzt prüfen', refresh: 'Updates suchen', upgrade: 'Updates einspielen', reboot: 'Neu starten', shutdown: 'Herunterfahren',
    edit: 'Bearbeiten', remove: 'Entfernen', save: 'Speichern', cancel: 'Abbrechen',
    name: 'Name', address: 'Adresse', port: 'Port', user: 'Benutzer', auth: 'Anmelden mit', authKey: 'SSH-Schlüssel', authPassword: 'Kennwort',
    password: 'Kennwort', passwordKeep: 'Leer lassen, um das gespeicherte Kennwort zu behalten',
    scan: 'Host-Schlüssel prüfen', fingerprint: 'Fingerabdruck des Servers', fpConfirm: 'Der Fingerabdruck stimmt mit dem Server überein',
    fpHint: 'Vergleiche ihn mit der Ausgabe von "ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub" auf dem Server.',
    keyTitle: 'SSH-Schlüssel von FerrumNix', keyCopy: 'Kopieren',
    keyHint: 'Trage diese Zeile beim Benutzer auf dem Server in ~/.ssh/authorized_keys ein.',
    keyMissing: 'Es gibt noch keinen SSH-Schlüssel. Erzeuge ihn unter Einstellungen, Plugins, FerrumTix, Einzelheiten, SSH-Schlüssel.',
    sudoHint: 'Updates und Neustart brauchen sudo ohne Kennwort für diesen Benutzer, etwa eine Datei in /etc/sudoers.d mit: {user} ALL=(root) NOPASSWD: ALL. Bei Anmeldung mit Kennwort wird das Kennwort für sudo verwendet.',
    freeOf: '{free} frei von {total}',
    confirmFirst: 'Bitte vergleiche unten den Fingerabdruck des Servers, setze den Haken und speichere erneut. Der Host-Schlüssel weist den Server aus, er ist auch bei Anmeldung mit Kennwort nötig.',
    os: 'System', kernel: 'Kernel', uptime: 'Läuft seit', load: 'Last', memory: 'Speicher', swap: 'Auslagerung', disks: 'Platten',
    updates: 'Updates', security: '{n} Sicherheit', noUpdates: 'Aktuell', rebootNeeded: 'Neustart nötig', failed: 'Fehlgeschlagene Dienste',
    checked: 'Geprüft {when}', never: 'Noch nicht geprüft', offline: 'Nicht erreichbar', since: 'zuletzt gesehen {when}',
    days: '{n} T', hours: '{n} Std', minutes: '{n} Min',
    confirmUpgrade: 'Alle Updates auf {name} jetzt einspielen?', confirmReboot: '{name} jetzt neu starten?', confirmShutdown: '{name} jetzt herunterfahren?', confirmOff: 'Danach ist der Server aus und muss am Gerät selbst wieder eingeschaltet werden.', confirmOwn: 'Achtung: Auf diesem Server läuft FerrumNix, es ist dann nicht mehr erreichbar.', confirmOwnGuest: 'Achtung: FerrumNix läuft auf {name}, einem Gast dieses Servers, und ist dann nicht mehr erreichbar.', confirmGuests: 'Seine {n} laufenden Gäste gehen mit aus.', confirmType: 'Zur Bestätigung "{name}" eingeben', wrongName: 'Der Name stimmte nicht, es ist nichts passiert.', off: 'hier heruntergefahren', ownHere: 'Hier läuft FerrumNix',
    confirmRemove: '{name} entfernen? Die gespeicherten Zugänge werden mit gelöscht.', running: 'Läuft', done: 'Fertig', failedRun: 'Fehlgeschlagen', of: '{n} von {m} laufen', lost: 'Verbindung unterbrochen. Die Aktion läuft weiter, sieh gleich noch einmal nach dem Stand.',
    noSudo: 'sudo ohne Kennwort nicht verfügbar', sudoDenied: 'sudo hat das gespeicherte Kennwort abgelehnt',
    autoremove: 'Unnötige Pakete entfernen', autoremoveN: 'Unnötige Pakete entfernen ({n})', confirmAutoremove: 'Nicht mehr benötigte Pakete auf {name} entfernen?',
    counted: 'Updates gezählt {when}', raid: 'Verbünde', raidOk: 'in Ordnung', raidBad: 'beeinträchtigt ({s})', notTracked: 'nur gemeldet, bitte in DSM einspielen', noData: 'Nichts gefunden.',
    reload: 'Aktualisieren', loading: 'Wird vom Server geladen ...',
    hi: { day: 'Tag', week: 'Woche', month: 'Monat', year: 'Jahr', cpu: 'CPU', mem: 'Speicher', swap: 'Auslagerung', load: 'Last', net: 'Netzwerk', rx: 'empfangen', tx: 'gesendet', disks: 'Platten', empty: 'Für diesen Zeitraum gibt es noch keine Messwerte. Gemessen wird jede Minute.', stats: 'jetzt {now}, Mittel {avg}, höchstens {max}', more: '{n} weitere Platten sind nicht gezeigt.' },
    al: { images: 'Neue Docker-Images', hint: 'Was dieser Server den Administratoren in der Glocke und auf ihren Geräten meldet. Jeder Zustand meldet sich einmal und erst wieder, nachdem er vorbei war.', down: 'Server nicht erreichbar und wieder da', services: 'Fehlgeschlagene Dienste', health: 'Fehler von Laufwerken, Verbünden und Pools', disk: 'Platte voller als', cpu: 'CPU stärker ausgelastet als', memory: 'Speicher voller als', containers: 'Container, die ausfallen, nicht gesund sind oder ständig neu starten', minutes: 'CPU und Speicher erst nach', min: 'Minuten', updates: 'Neue Updates', hot: 'Laufwerke, die zu heiß werden', hotHdd: 'Festplatten und SATA-SSDs ab', hotNvme: 'NVMe ab', hotMinutes: 'Erst nach', drives: 'Eigene Grenzen für einzelne Laufwerke', drivesHint: 'Leer heißt die Grenze darüber. Gelesen alle 15 Minuten; schlafende und kühle, unbeschäftigte Laufwerke bleiben in Ruhe. Braucht sudo und smartctl.', now: 'jetzt {n} °C', off: 'nie', all: 'Für alle Server übernehmen', saved: 'Gespeichert' },
    he: { title: 'Gesundheit der Laufwerke', check: 'Laufwerke jetzt prüfen', checked: 'Geprüft {when}', never: 'Noch nicht geprüft. Die Prüfung braucht sudo und läuft alle paar Stunden.', noSmart: 'Auf dem Server fehlt smartctl (Paket smartmontools). Ohne es gibt es keine Werte der Laufwerke.', noneFound: 'Kein Laufwerk liefert Werte (bei virtuellen Platten üblich).', ok: 'in Ordnung', warning: 'Fehler gefunden', error: 'Selbstprüfung fehlgeschlagen', standby: 'schläft, nicht geweckt', unknown: 'unbekannt', hours: '{n} Stunden', wear: '{n} % abgenutzt', realloc: '{n} ersetzte Sektoren', pending: '{n} wartende Sektoren', uncorr: '{n} nicht lesbare Sektoren', media: '{n} Datenfehler', poolErr: '{n} Fehler' },
    up: { title: 'Updates auf mehreren Servern', open: 'Mehrere aktualisieren', hint: 'Die Server kommen nacheinander dran, Proxmox-Knoten zuletzt. Für jeden gelten seine eigenen Einstellungen unter Updates, etwa ein Snapshot davor.', none: 'Auf keinem Server warten Updates.', install: 'Auf {n} Servern einspielen', search: 'Auf {n} Servern suchen', confirm: 'Alle Updates auf diesen Servern jetzt einspielen?', stop: 'Nach diesem Server anhalten', stopping: 'Hält nach diesem Server an', auto: 'automatisch gestartet', all: 'Alle', count: '{n} Updates', sec: '{n} Sicherheit', dsm: 'nur in DSM',
      st: { waiting: 'wartet', running: 'läuft', ok: 'fertig', failed: 'fehlgeschlagen', skipped: 'übersprungen' } },
    pl: { autoTitle: 'Automatische Updates', auto: 'Updates automatisch einspielen', hint: 'In diesem Zeitfenster spielt das Plugin einmal alle wartenden Updates ein und meldet danach das Ergebnis. Anfangs aus.', dsm: 'Updates von DSM werden nur gemeldet. Bitte in DSM einspielen.', from: 'Von', to: 'bis', days: 'An diesen Tagen (ohne Haken: jeden Tag)', reboot: 'Danach neu starten, wenn es nötig ist', snapTitle: 'Vorher ein Snapshot', snap: 'Vor jedem Einspielen einen Proxmox-Snapshot anlegen', snapHint: 'Für Server, die Gast auf einem deiner Proxmox-Server sind. Scheitert der Snapshot, wird nichts eingespielt. Gilt auch für Updates von Hand.', guest: 'Dieser Server ist der Gast', choose: 'Bitte wählen', keep: 'Die neuesten', keep2: 'dieser Snapshots behalten', noNode: 'Keiner deiner Server ist ein Proxmox-Knoten.', guess: 'Vorschlag, der Name passt', tz: 'Letzter automatischer Lauf: {when}', saved: 'Gespeichert' },
    tags: 'Schlagwörter', tagsHint: 'Mit Komma getrennt, etwa Familie, Produktiv', confirmSnap: 'Vorher wird ein Snapshot angelegt.',
    vw: { label: 'Teile dieses Bereichs', device: 'Gerät', drives: 'Laufwerke', net: 'Netzwerk', cards: 'Karten', programs: 'Programme', units: 'Systemdienste', projects: 'Projekte', containers: 'Container', volumes: 'Volumes', images: 'Images', auto: 'Automatisch', guests: 'Gäste', storage: 'Speicher', backups: 'Sicherungen', packages: 'Pakete', shares: 'Freigaben', replicas: 'Replikation', proxy: 'Reverse Proxy' },
    tab: { updates: 'Updates', history: 'Verlauf', alerts: 'Hinweise', overview: 'Überblick', hardware: 'Hardware', processes: 'Prozesse', services: 'Dienste', docker: 'Docker', proxmox: 'Proxmox', dsm: 'DSM', terminal: 'Terminal', tile: 'Kachel' },
    hw: { product: 'Gerät', board: 'Mainboard', bios: 'BIOS', virt: 'Virtualisierung', cpu: 'Prozessor', cores: '{c} Kerne, {t} Threads', memory: 'Arbeitsspeicher', disks: 'Laufwerke', nets: 'Netzwerk', pci: 'Karten und Controller', temps: 'Temperaturen', hdd: 'Festplatte', ssd: 'SSD', nvme: 'NVMe', virtual: 'virtuell', down: 'nicht verbunden' },
    proc: { total: '{n} Prozesse, gezeigt sind die mit der meisten Last. 100 % CPU ist ein voller Kern.', byCpu: 'Nach CPU', byMem: 'Nach Speicher', user: 'Benutzer', cpu: 'CPU', mem: 'Speicher', age: 'Läuft seit', cmd: 'Befehl' },
    svc: { versions: 'Programme und Versionen', hint: 'Programme, die auf dem Server selbst installiert sind. Was in Containern läuft, steht unter Docker.', unitLog: 'Log, letzte Zeilen', unitStatus: 'Status (systemctl status)', unitEmpty: 'Keine Einträge. Ältere hat der Server womöglich schon gelöscht.', unitNoRoot: 'Ohne sudo gelesen: Das Log kann unvollständig sein.', unitsHint: 'Fehlgeschlagene zuerst, dann die laufenden Dienste. Ein Klick zeigt Status und Log.', active: 'läuft', inactive: 'gestoppt', failed: 'fehlgeschlagen' },
    dk: { newImage: 'neues Image', imgCurrent: 'aktuell', imgLocal: 'hier gebaut', imgUnknown: 'nicht verglichen', noProjects: 'Noch keine Projekte.', imgCheck: 'Nach neuen Images suchen', imgChecked: 'Mit den Registrys verglichen {when}', imgNever: 'Noch nicht mit den Registrys verglichen', imgAuth: '{n} Images brauchen eine Anmeldung bei ihrer Registry und lassen sich nicht vergleichen.', files: 'Dateien bearbeiten', live: 'Live', liveOn: 'Live, anhalten',
      fHint: 'Vor dem Speichern prüft docker compose die neue Fassung; die alte bleibt als Kopie daneben (die neuesten fünf). Speichern allein ändert nichts an den laufenden Containern, das macht „Anwenden“.', fDsm: 'Gehört das Projekt zum Container Manager, führt der womöglich eine eigene Kopie der Datei. Dann ändere sie dort.', fNew: 'gibt es noch nicht, entsteht beim Speichern', fSave: 'Prüfen und speichern', fApply: 'Anwenden', fSaved: 'Gespeichert', fCopy: 'Gespeichert, die alte Fassung heißt {name}', fClose: 'Schließen', cApply: 'Geänderte Container von {name} jetzt neu erstellen?', cDiscard: 'Nicht gespeicherte Änderungen verwerfen?',
      bad: { stopped: 'ausgefallen', unhealthy: 'nicht gesund', loop: 'startet ständig neu' }, own: 'FerrumNix selbst', auto: 'automatisch', notStarted: 'nicht gestartet', info: 'Einzelheiten', sort: 'Sortieren', byName: 'Nach Name', byCpu: 'Nach CPU', byMem: 'Nach Speicher',
      newProject: 'Neues Projekt', nHint: 'Legt auf dem Server einen Ordner mit einer compose.yaml an und startet das Projekt. Vorher prüft docker compose die Datei; ist sie fehlerhaft, entsteht nichts.', nDsm: 'Auf Synology DSM erscheint das Projekt danach im Container Manager unter Container, aber nicht unter Projekt.', nName: 'Name (Kleinbuchstaben, Ziffern, - und _)', nDir: 'Ordner auf dem Server', nFile: 'compose.yaml', nEnv: 'Variablen und Kennwörter (.env, freiwillig)', nCreate: 'Anlegen und starten', nAdopt: 'Datei im Ordner übernehmen', nAdoptHint: 'Liegt im Ordner schon eine compose-Datei, nimmt „Datei im Ordner übernehmen“ das Projekt in die Liste auf, ohne es zu starten.',
      removeProject: 'Entfernen', removeTitle: 'Projekt {name} entfernen', removeAsk: 'Container und Netzwerke des Projekts werden entfernt. Die Dateien im Ordner bleiben. Was soll mit seinen Volumes geschehen, in denen Datenbanken und andere Daten liegen?', keepVolumes: 'Volumes behalten', dropVolumes: 'Volumes mit löschen', cWipe: 'Alle Volumes von {name} endgültig löschen? Die Daten darin lassen sich nicht zurückholen.',
      volumes: 'Volumes', vHint: 'In Volumes liegen die Daten von Containern. Unbenutzte hängen an keinem Container, auch an keinem gestoppten. Sie können trotzdem noch Daten eines entfernten Projekts enthalten.', vNone: 'Keine Volumes.', vUnused: 'unbenutzt', vUsed: 'benutzt von {names}', cVolume: 'Volume {name} endgültig löschen? Seine Daten lassen sich nicht zurückholen.',
      autoTitle: 'Automatisch aktualisieren', aHint: 'In diesem Zeitfenster sucht das Plugin einmal nach neuen Images und aktualisiert die angehakten Projekte nacheinander. Das Ergebnis bekommst du als Hinweis.', aOwn: 'In diesem Projekt läuft FerrumNix oder FerrumTix. Es kommt zuletzt dran und wartet, solange FerrumNix eine Sicherung ausführt. FerrumNix ist dann kurz nicht erreichbar; vor jeder größeren Änderung an seiner Datenbank legt es selbst eine Kopie an.', aNone: 'Auf diesem Server gibt es keine Projekte.', aLast: 'Letzter Lauf {when}', ownNote: 'FerrumNix startet bei diesem Update neu. Das Ergebnis kommt als Hinweis in der Glocke.',
      image: 'Image', created: 'Erstellt', started: 'Gestartet', ended: 'Beendet', exit: 'Rückgabewert', oom: 'beendet, weil der Speicher ausging', restarts: 'Neustarts durch Docker', policy: 'Neustart-Regel', user: 'Benutzer', privileged: 'privilegiert', memLimit: 'Speichergrenze', health: 'Gesundheitsprüfung', mounts: 'Volumes und Ordner', networks: 'Netzwerke', readOnly: 'nur lesen', noPolicy: 'keine', containers: 'Container', projects: 'Projekte (compose)', none: 'Keine Container.', start: 'Starten', stop: 'Stoppen', restart: 'Neu starten', remove: 'Entfernen', logs: 'Log', update: 'Aktualisieren', prune: 'Unbenutzte Images entfernen', images: '{n} Images, davon frei zu machen: {r}',
      cStop: 'Container {name} stoppen?', cRemove: 'Container {name} entfernen? Seine Volumes bleiben.', cUpdate: 'Neue Images für {name} holen und geänderte Container neu erstellen?', cPStop: 'Alle Container von {name} stoppen?', cPrune: 'Alle Images entfernen, die kein Container benutzt?' },
    tm: { title: 'Terminal auf {name}', inDocker: 'im Container {c}', inLxc: 'im LXC {c}', connecting: 'Verbindung wird aufgebaut ...', open: 'verbunden', lost: 'Verbindung verloren, neuer Versuch ...', ended: 'Die Sitzung ist beendet.', endedLost: 'Die Verbindung zum Server ist beendet.', taken: 'Diese Sitzung ist jetzt in einem anderen Fenster offen.', again: 'Neu öffnen', here: 'Hier weitermachen', quit: 'Sitzung beenden', copy: 'Kopieren', paste: 'Einfügen', copied: 'Kopiert', smaller: 'Kleinere Schrift', larger: 'Größere Schrift', keys: 'Sondertasten', button: 'Terminal', toHost: 'Terminal des Servers',
      hint: 'Verlässt du diese Seite, läuft die Sitzung noch 10 Minuten weiter und geht weiter, wenn du zurückkommst. Fragt sudo nach einem Kennwort, ist das von {user} auf dem Server gemeint.', cQuit: 'Sitzung beenden? Programme, die darin laufen, werden beendet.', pasteAsk: 'Text zum Einfügen',
      proxy: 'Keine Verbindung zum Terminal. Läuft FerrumNix hinter einem Reverse Proxy, muss dieser Websockets weiterreichen. Wie das geht, steht im Handbuch im Kapitel FerrumTix.' },
    px: { guests: 'Virtuelle Maschinen und Container', storage: 'Speicher', backups: 'Letzte Sicherungen', none: 'Keine Gäste auf diesem Knoten.', start: 'Starten', shutdown: 'Herunterfahren', stop: 'Ausschalten', reboot: 'Neu starten', snapshots: 'Snapshots', backup: 'Sichern', running: 'läuft', stopped: 'aus', template: 'Vorlage',
      newSnap: 'Neuer Snapshot', snapName: 'Name des Snapshots (Buchstaben, Ziffern, _ und -)', noSnaps: 'Keine Snapshots.', rollback: 'Zurückspielen', del: 'Löschen', chooseStorage: 'Wohin soll {name} gesichert werden?', noStorage: 'Kein Speicher dieses Knotens nimmt Sicherungen auf.',
      cShutdown: '{name} herunterfahren?', cStop: '{name} sofort ausschalten? Nicht gespeicherte Daten darin gehen verloren.', cReboot: '{name} neu starten?', cRollback: '{name} auf den Snapshot {snap} zurückspielen? Alles seitdem geht verloren.', cDel: 'Snapshot {snap} von {name} löschen?',
      set: 'Ändern', clone: 'Klonen', name: 'Name', cores: 'Prozessorkerne', perSocket: 'Prozessorkerne je Sockel ({n} Sockel)', coresAll: 'alle', memMB: 'Speicher in MB', swapMB: 'Auslagerung in MB', onboot: 'Zusammen mit dem Knoten starten', order: 'Platz in der Startreihenfolge', orderNone: 'keiner',
      nodeHas: 'Der Knoten hat {c} Kerne und {m} Speicher.', balloon: 'Wird es auf dem Knoten knapp, gibt die Maschine Speicher bis auf {m} zurück.', vmLater: 'Bei einer laufenden virtuellen Maschine gelten Kerne und Speicher meist erst nach Neu starten hier im Plugin oder nach Aus- und Einschalten. Ein Neustart von innen genügt nicht.', lxcNow: 'Bei einem Container gelten Kerne und Speicher sofort, der Name nach dem nächsten Start.', pending: 'Wartet auf den nächsten Start: {list}', cLower: '{name} im laufenden Betrieb weniger Speicher geben? Braucht er mehr, werden Programme darin beendet.',
      cloneId: 'Neue Nummer', cloneStore: 'Speicher für die Kopie', sameStore: 'derselbe wie beim Original', linked: 'Verknüpfte Kopie: sofort fertig und klein, braucht aber dauerhaft die Vorlage', doClone: 'Jetzt klonen', cloneHint: 'Die Kopie bekommt eine neue Netzwerkadresse (MAC) und startet nicht von selbst. Innen ist sie derselbe Rechner: Gib ihr einen eigenen Namen und, wenn das Original eine feste IP-Adresse hat, eine eigene Adresse, bevor beide laufen.', cloneRunVM: 'Die Maschine läuft. Die Kopie ist dann in einem Zustand wie nach einem Stromausfall; am saubersten ist sie, wenn die Maschine aus ist.', cloneRunCT: 'Der Container läuft. Das Plugin legt für die Kopie einen Snapshot an und entfernt ihn danach.' },
    ds: { download: 'Herunterladen', encrypted: 'verschlüsselt', recycle: 'Papierkorb', used: '{used} belegt', quota: '{used} von {quota}', onVolume: 'Volume', snapshots: 'Snapshots', newSnap: 'Snapshot anlegen', snapNote: 'Notiz zum Snapshot (freiwillig)', noSnaps: 'Keine Snapshots.', snapAuto: 'nach Zeitplan', snapLocked: 'gesperrt', snapOwn: 'von FerrumTix', del: 'Löschen', cDelSnap: 'Snapshot von {when} löschen? Dieser Stand lässt sich danach nicht mehr zurückholen.', delSel: 'Auswahl löschen', cDelSnaps: '{n} Snapshots von {name} löschen? Diese Stände lassen sich danach nicht mehr zurückholen.', snapReplica: 'für die Replikation nötig', sync: 'Jetzt übertragen', cSync: 'Von {name} jetzt einen Snapshot machen und auf {peer} übertragen?', noPlans: 'Es ist keine Replikation eingerichtet.', replFail: 'DSM gibt die Pläne nicht in der erwarteten Form heraus.', replTo: 'an {peer}', replFrom: 'von {peer}', replLocal: 'ein anderes Volume dieses Geräts', replLun: 'LUN', replNever: 'noch nichts übertragen', replLast: 'zuletzt {when}, {size}', replFailed: 'fehlgeschlagen {when}', replNext: 'nächste {when}', replBusy: 'überträgt', replStart: 'startet', replHint: 'Pläne legst du in DSM mit Snapshot Replication an und änderst sie auch dort. Starten lässt sich eine Übertragung nur auf dem Gerät, das sendet.', snapHint: 'Gesperrte Snapshots und solche, die die Replikation noch braucht, lassen sich hier nicht löschen. Einzelne Dateien und Ordner holst du über Durchsuchen zurück. Die ganze Freigabe zurückspielen kannst du in DSM mit Snapshot Replication.', browse: 'Durchsuchen', allSnaps: 'Alle Snapshots', pickAll: 'Alle auswählen', picked: '{n} ausgewählt', clear: 'Auswahl aufheben', restore: 'Wiederherstellen', restoreName: 'Wiederhergestellt {date}', cRestore: 'Auswahl ({n}) aus dem Snapshot von {when} wiederherstellen?', cRestoreMore: 'Sie kommt in den neuen Ordner "{folder}" in der Freigabe {name}. Überschrieben wird nichts. Die Dateien bekommen die Rechte der Freigabe, auch wenn sie in einem Ordner lagen, den weniger Leute sehen durften.', emptyDir: 'Dieser Ordner ist leer.', cut: 'Nur die ersten {n} Einträge werden gezeigt.', tooMany: 'Zu viele einzelne Einträge. Wähle ganze Ordner oder stelle in mehreren Schritten wieder her.', link: 'Verknüpfung',
      proxy: 'Reverse Proxy', proxyNone: 'Keine Regeln.', proxyFail: 'DSM gibt die Regeln nicht in der erwarteten Form heraus. Hier lässt sich deshalb nichts ändern.', newRule: 'Neue Regel', edit: 'Bearbeiten', rule: 'Beschreibung', from: 'Erreichbar unter', to: 'Leitet weiter an', proto: 'Protokoll', host: 'Hostname', anyHost: 'jeder Name', port: 'Port', hsts: 'HSTS: Browser benutzen für diesen Namen fortan nur noch HTTPS', ws: 'Websockets weiterreichen (Terminal, Live-Anzeigen)', timeout: 'Sekunden ohne Antwort, bis er aufgibt', headers: 'Eigene Kopfzeilen dieser Regel bleiben: {list}', access: 'Zugriffsprofil', accessNote: 'Das Zugriffsprofil dieser Regel bleibt.', certHint: 'Für einen neuen Namen mit HTTPS wählst du das Zertifikat in DSM unter Systemsteuerung, Sicherheit, Zertifikat, Einstellungen. Bis dahin nimmt DSM sein Standardzertifikat.', cRule: 'Regel {name} löschen? Der Dienst ist dann unter {from} nicht mehr erreichbar.', cSelf: 'Über diese Regel bist du gerade verbunden. Stimmen die neuen Angaben nicht, ist FerrumNix unter dieser Adresse nicht mehr erreichbar, und du musst die Regel in DSM richtigstellen. Trotzdem speichern?', cSelfDel: 'Über diese Regel bist du gerade verbunden. Ohne sie ist FerrumNix unter dieser Adresse nicht mehr erreichbar. Trotzdem löschen?', packages: 'Pakete', shares: 'Freigaben', start: 'Starten', stop: 'Stoppen', running: 'läuft', stopped: 'gestoppt', update: 'Update {v}', newDsm: 'Neue DSM-Fassung: {v}. Bitte in DSM selbst einspielen.', noRoot: 'Freigaben und Updates brauchen sudo (ein Benutzer der Gruppe administrators, angemeldet mit Kennwort).', cStop: 'Paket {name} stoppen?' },
    tl: { hint: 'Dieser Server hat in der Übersicht von FerrumNix seine eigene Kachel. Wähle, was sie zeigt. Wo sie steht und ob du sie siehst, legst du in der Übersicht unter Anpassen fest.', show: 'Kachel für diesen Server zeigen', all: 'Auswahl für alle Server übernehmen', saved: 'Gespeichert',
      f: { containers: 'Laufende Container (Docker)', images: 'Neue Images (Docker)', cpu: 'CPU', health: 'Fehler der Laufwerke', uptime: 'Läuft seit', load: 'Last', memory: 'Speicher', swap: 'Auslagerung', disk: 'Vollste Platte', disks: 'Alle Platten', raid: 'Verbünde (RAID, ZFS)', guests: 'Laufende Gäste (Proxmox)', updates: 'Updates', reboot: 'Neustart nötig', failed: 'Fehlgeschlagene Dienste', kernel: 'Kernel', address: 'Adresse', checked: 'Zeit der Prüfung' } },
    err: {
      snapshot_locked: 'Einer der Snapshots ist gesperrt oder wird für die Replikation gebraucht. Gelöscht wurde nichts.', replica_running: 'Eine Übertragung dieses Plans läuft schon.', replica_not_possible: 'DSM lässt für diesen Plan gerade keine Übertragung zu. Sieh in Snapshot Replication nach dem Plan.', only_links: 'Die Auswahl besteht nur aus Verknüpfungen, ihre Ziele gehören nicht dazu.', download_expired: 'Der Download ist abgelaufen. Bitte starte ihn neu.', snapshot_gone: 'Den Snapshot oder diesen Ordner darin gibt es nicht mehr.', not_enough_space: 'Auf dem Volume ist nicht genug Platz frei.',
      project_exists: 'Ein Projekt mit diesem Namen gibt es schon.', project_files_exist: 'Im Ordner liegt schon eine compose-Datei oder eine .env. Übernimm die Datei im Ordner oder wähle einen anderen.', project_no_file: 'In diesem Ordner liegt keine compose-Datei.', own_project: 'In diesem Projekt laufen FerrumNix oder FerrumTix. Stoppe oder entferne es direkt auf dem Server.', proxy_changed: 'Die Regel hat sich in DSM inzwischen geändert. Lade neu und öffne sie noch einmal.', proxy_taken: 'Eine andere Regel benutzt diesen Namen und Port schon.', proxy_port_in_use: 'Ein anderer Dienst benutzt diesen Port schon.', proxy_bad_host: 'DSM nimmt diesen Hostnamen nicht an.', dsm_refused: 'DSM hat das abgelehnt oder anders geantwortet als erwartet.',
      file_changed: 'Die Datei hat sich auf dem Server inzwischen geändert. Lade sie neu.', file_too_large: 'Die Datei ist größer als 256 KB.', file_not_text: 'Das ist keine Textdatei.', file_denied: 'Die Datei lässt sich an diesem Ort nicht lesen oder schreiben.', compose_invalid: 'docker compose lehnt diese Fassung ab, es wurde nichts gespeichert:', registry_failed: 'Registry antwortet nicht', registry_auth: 'Anmeldung nötig',
      terminal_limit: 'Es sind zu viele Terminals offen. Beende erst eines.', terminal_failed: 'Der Server öffnet kein Terminal.',
      guest_changed: 'Die Einstellungen dieses Gasts haben sich inzwischen geändert, es wurde nichts gespeichert. Öffne sie noch einmal.', guest_too_much: 'So viele Kerne oder so viel Speicher hat der Knoten nicht.',
      updates_invalid: 'Bitte prüfe Zeitfenster und Gast.', snapshot_failed: 'Der Snapshot ist fehlgeschlagen, es wurde nichts eingespielt. Siehe Ausgabe.',
      alerts_invalid: 'Schwellen gehen von 50 bis 100 Prozent und von 30 bis 110 °C, die Zeit von 1 bis 240 Minuten (Laufwerke bis 1440).',
      host_exists: 'Einen Server mit diesem Namen gibt es schon.', host_invalid: 'Bitte prüfe Name, Adresse, Port und Benutzer.',
      host_not_found: 'Der Server wurde nicht gefunden.', connect_failed: 'Keine Verbindung zum Server.', auth_failed: 'Anmeldung fehlgeschlagen.',
      host_key_changed: 'Der Host-Schlüssel des Servers hat sich geändert. Wenn das so sein soll, bearbeite den Server und bestätige den neuen Schlüssel.',
      host_key_unconfirmed: 'Bitte prüfe und bestätige den Host-Schlüssel.', no_credential: 'Kein SSH-Schlüssel oder Kennwort gespeichert.',
      timeout: 'Der Server hat nicht rechtzeitig geantwortet.', busy: 'Auf diesem Server läuft schon eine Aktion.', bad_action: 'Für diesen Server nicht möglich.',
      action_failed: 'Die Aktion ist fehlgeschlagen, siehe Ausgabe.', probe_failed: 'Die Prüfung ist fehlgeschlagen.', no_sudo: 'Das braucht sudo, der Benutzer darf es aber nicht (oder nur mit Kennwort).',
    },
  },
}

const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])

// locale: Sprache der Seite, für Dezimalzeichen (gesetzt bei jedem Zeichnen).
let locale

function bytes(n) {
  if (!n) return '0 B'
  const u = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  while (n >= 1024 && i < u.length - 1) {
    n /= 1024
    i++
  }
  return n.toLocaleString(locale, n >= 10 || i === 0 ? { maximumFractionDigits: 0 } : { minimumFractionDigits: 1, maximumFractionDigits: 1 }) + ' ' + u[i]
}

// niceMax rundet den größten Wert auf eine glatte obere Grenze der Achse (base 1024 für Byte).
function niceMax(v, base = 1000) {
  if (v <= 0) return base === 1024 ? 1024 : 1
  let unit = 1
  if (base === 1024) while (v / unit >= 1024) unit *= 1024
  const p = 10 ** Math.floor(Math.log10(v / unit))
  return ([1, 2, 4, 6, 8, 10].find((m) => m * p >= v / unit) || 10) * p * unit
}

// Das Terminal (loadTerminal, loadFit, terminalCSS) hängt das Plugin beim Ausliefern an (ui.go).
let termLib = null

// Auf hellem Grund sind Gelb, Weiß und die hellen Farben der Vorgabe nicht lesbar.
const lightColors = { black: '#24292f', red: '#cf222e', green: '#116329', yellow: '#7d4e00', blue: '#0969da', magenta: '#8250df', cyan: '#1b7c83', white: '#57606a', brightBlack: '#57606a', brightRed: '#a40e26', brightGreen: '#1a7f37', brightYellow: '#633c01', brightBlue: '#218bff', brightMagenta: '#a475f9', brightCyan: '#3192aa', brightWhite: '#24292f' }

function matchesDark(color) {
  const c = document.createElement('canvas').getContext('2d')
  c.fillStyle = color
  const hex = c.fillStyle
  if (!/^#[0-9a-f]{6}$/i.test(hex)) return true
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16))
  return r * 0.299 + g * 0.587 + b * 0.114 < 128
}

// driveKey erkennt ein Laufwerk wie der Server an der Seriennummer, sonst an Name und Modell.
const driveKey = (d) => d.serial || d.dev + '|' + (d.model || '')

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
    this.area = null // geladener Bereich {key, data, error, loading}
    this.procSort = 'cpu'
    this.dockSort = 'name'
    this.stats = null // Verbrauch der Container: {host, data}
    this.range = 'day' // Zeitraum des Verlaufs
    this.tag = '' // Filter der Liste
    this.pick = null // gewählte Server auf der Seite updates, null: die mit Updates
    this.batch = null // laufende oder letzte Reihe
    this.drafts = new Map() // nicht gespeicherte Dateien: Gerät und Pfad zu Text
    this.guests = null // Gäste aller Proxmox-Knoten
    this.term = null // offenes Terminal, siehe openTerminal
    this.sub = null // aufgeklappt: {key, kind: 'logs' | 'snapshots' | 'files' | 'set' | 'clone', name, guest, data, error}
  }

  get tr() {
    const lang = String(this.ferrumnix?.lang || 'en').split('-')[0]
    return T[lang] || T.en
  }

  t(key, vars = {}) {
    const find = (o) => key.split('.').reduce((x, k) => x?.[k], o)
    let s = find(this.tr) ?? find(T.en) ?? key
    for (const [k, v] of Object.entries(vars)) s = s.replaceAll('{' + k + '}', v)
    return s
  }

  errText(err) {
    const code = err?.code || err?.data?.error || ''
    return this.tr.err[code] || T.en.err[code] || this.ferrumnix?.errorText?.(err) || String(err?.message || err)
  }

  set path(p) {
    const next = String(p || '').split('?')[0]
    if (next === this._path) return
    const hostOf = (x) => x.split('/').slice(0, 2).join('/')
    // Beim Wechsel zwischen den Bereichen eines Geräts bleibt die laufende Aktion sichtbar.
    if (hostOf(next) !== hostOf(this._path)) this.run = null
    const areaOf = (x) => x.split('/').slice(0, 3).join('/')
    const sameArea = this.tab() !== 'terminal' && areaOf(next) === areaOf(this._path) && !!this.current()?.data
    this._path = next
    this.sub = null
    this.form = null
    this.error = ''
    this.healthError = ''
    if (!this.isConnected) return // connectedCallback lädt
    // Nur der Unterbereich wechselt: seine Angaben sind schon da.
    if (sameArea) {
      this.render()
      return this.loadView()
    }
    // Bekannte Geräte gleich zeigen und den Bereich sofort holen, ohne auf die Geräteliste zu warten.
    const parts = next.split('/')
    if (next === '' ? this.hosts : parts[2] !== 'edit' && this.hostById(parts[1])) {
      this.render()
      this.loadPart()
      this.load(true)
    } else this.load()
  }

  get path() {
    return this._path
  }

  connectedCallback() {
    this.load()
    // Solange die Seite zu sehen ist, misst das Plugin alle 30 Sekunden (live in load); gefragt wird
    // doppelt so oft, damit ein neuer Stand bald erscheint.
    this.timer = setInterval(() => {
      if (!this.form && !document.hidden && this._path !== 'updates' && this.tab() !== 'terminal') this.load(true, true)
    }, 15000)
    this.statTimer = setInterval(() => this.loadStats(), 10000)
  }

  disconnectedCallback() {
    clearInterval(this.timer)
    clearInterval(this.statTimer)
    clearTimeout(this.runTimer)
    clearTimeout(this.batchTimer)
    clearTimeout(this.logTimer)
    clearTimeout(this.lagTimer)
    clearTimeout(this.replTimer)
    this.leaveTerminal()
  }

  // editing: gerade füllt jemand ein Formular aus oder liest eine Kurve oder ein Log; dann nicht neu zeichnen.
  editing() {
    return this.form || this.sub?.browse || this.sub?.del?.size || ['files', 'set', 'clone', 'new', 'proxy', 'unit', 'logs', 'info'].includes(this.sub?.kind) || ['tile', 'alerts', 'history', 'updates'].includes(this.tab()) || this._path.endsWith('/docker/auto')
  }

  async load(quiet = false, tick = false) {
    if (!this.ferrumnix) return
    const p = this._path.split('/')
    const live = document.hidden ? '' : p[0] === 'hosts' && p[1] ? p[1] : this._path === '' ? 'all' : ''
    try {
      this.hosts = await this.ferrumnix.get('/hosts' + (live ? '?live=' + encodeURIComponent(live) : ''))
      if (!quiet) this.error = ''
    } catch (err) {
      this.error = this.errText(err)
    }
    const parts = this._path.split('/')
    if ((this._path === 'add' || parts[2] === 'edit') && !this.form) this.openForm(parts[0] === 'hosts' ? this.hostById(parts[1]) : null)
    if (!tick || !this.editing()) this.render()
    if (!quiet) this.loadPart()
  }

  // current ist der geladene Bereich, wenn er zur offenen Seite gehört, sonst null: die Daten eines
  // anderen Bereichs oder Geräts dürfen nie gezeichnet werden.
  current() {
    return this.area?.key === this._path.split('/')[1] + '/' + this.tab() ? this.area : null
  }

  // tab ist der offene Bereich eines Geräts, '' sonst.
  tab() {
    const p = this._path.split('/')
    return p[0] === 'hosts' && p[1] ? p[2] || 'overview' : ''
  }

  // views sind die Unterbereiche des offenen Bereichs mit ihrer Zahl; leere fehlen. Der erste steht
  // ohne Unterpfad in der Adresse.
  views(tab, d, h) {
    const n = (key, list) => (list?.length ? [[key, list.length]] : [])
    if (tab === 'hardware') return [['device'], ['drives'], ...n('net', d.nets), ...n('cards', d.pci)]
    if (tab === 'services') return [['programs'], ...n('units', d.units)]
    if (tab === 'docker') return [['projects', d.projects.length], ['containers', d.containers.length], ['volumes'], ['images', new Set((h.status?.images?.items || []).filter((x) => x.state === 'new').flatMap((x) => x.containers)).size, 'new'], ['auto']]
    if (tab === 'proxmox') return [['guests', d.guests.length], ...n('storage', d.storage), ...n('backups', d.backups)]
    if (tab === 'dsm') return [['packages', d.packages.length], ...(d.noRoot ? [] : [['shares', d.shares.length], ...(d.packages.some((x) => x.id === 'SnapshotReplication') ? [['replicas']] : []), ['proxy', d.proxy?.length]])]
    return []
  }

  // view ist der offene Unterbereich.
  view(tab, d, h) {
    const list = this.views(tab, d, h).map((x) => x[0])
    const want = this._path.split('/')[3] || ''
    return list.includes(want) ? want : list[0] || ''
  }

  // loadView holt, was nur ein Unterbereich braucht.
  loadView() {
    const id = this._path.split('/')[1]
    const d = this.current()?.data
    if (this.tab() === 'services' && d && this.wantUnit) {
      const unit = this.wantUnit
      this.wantUnit = ''
      return this.openUnit({ id }, unit).then(() => this.querySelector(`[data-unit="${CSS.escape(unit)}"]`)?.scrollIntoView({ block: 'center' }))
    }
    if (this.tab() === 'dsm' && d && this.view('dsm', d) === 'replicas') return this.openReplicas(id)
    if (this.tab() !== 'docker' || !d) return
    const view = this.view('docker', d, this.hostById(id) || {})
    if (view === 'volumes') this.openSub({ kind: 'volumes' }, () => this.ferrumnix.get(`/hosts/${encodeURIComponent(id)}/volumes`))
    if (view === 'containers') this.loadStats()
  }

  // loadPart holt den offenen Bereich frisch vom Gerät. Antworten eines inzwischen verlassenen
  // Bereichs werden verworfen.
  async loadPart() {
    const tab = this.tab()
    if (this._path === 'updates') return this.loadBatch()
    if (tab === 'updates') return this.loadGuests()
    if (!['history', 'hardware', 'processes', 'services', 'docker', 'proxmox', 'dsm'].includes(tab)) return
    const id = this._path.split('/')[1]
    const key = id + '/' + tab
    const part = { key, data: this.area?.key === key ? this.area.data : null, error: '', loading: true }
    this.area = part
    this.render()
    try {
      part.data = await this.ferrumnix.get('/hosts/' + encodeURIComponent(id) + '/' + tab + (tab === 'history' ? '?range=' + this.range : ''))
    } catch (err) {
      part.error = this.errText(err)
      part.data = null
    }
    part.loading = false
    if (this.area === part) this.render()
    if (this.area === part && !part.error) this.loadView()
  }

  // loadStats holt den Verbrauch der Container, solange der Bereich Docker offen ist. Getauscht wird
  // nur der Text, damit nichts springt; sortiert wird beim nächsten Zeichnen.
  async loadStats() {
    const id = this._path.split('/')[1]
    if (this.tab() !== 'docker' || document.hidden || !this.current()?.data || this.statBusy || this.run?.running) return
    this.statBusy = true
    try {
      this.stats = { host: id, data: await this.ferrumnix.get(`/hosts/${encodeURIComponent(id)}/stats`) }
      const sorted = this.dockSort !== 'name' && !this.statDrawn
      this.statDrawn = true
      if (sorted && !this.editing()) this.render()
      else this.querySelectorAll('[data-stat]').forEach((el) => (el.textContent = this.statText(el.dataset.stat)))
    } catch {
      // Ohne Verbrauch bleibt die Liste, wie sie ist.
    }
    this.statBusy = false
  }

  statText(name) {
    const x = this.stats?.host === this._path.split('/')[1] && this.stats.data[name]
    if (!x) return ''
    return `CPU ${x.cpu.toLocaleString(locale, { maximumFractionDigits: x.cpu < 10 ? 1 : 0 })} % · ${this.t('memory')} ${bytes(x.mem)}`
  }

  hostById(id) {
    return (this.hosts || []).find((h) => h.id === id) || null
  }

  go(sub) {
    this.ferrumnix.navigate(sub)
  }

  // --- Darstellung ---

  render() {
    locale = this.ferrumnix?.lang || undefined
    if (this.term && (this.tab() !== 'terminal' || this.form || this.term.key !== this.termKey())) this.leaveTerminal()
    if (this.form) return this.renderForm()
    const parts = this._path.split('/')
    if (parts[0] === 'hosts' && parts[1]) return this.renderHost(this.hostById(parts[1]))
    if (parts[0] === 'updates') return this.renderUpdates()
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
    const pct = total > 0 ? Math.floor((used * 100) / total) : 0
    const lvl = pct >= 90 ? 'error' : pct >= 75 ? 'warning' : 'ok'
    return `<span class="ftl-bar"><span class="${lvl}" style="width:${pct}%"></span></span><span class="ftl-pct">${pct} %</span>`
  }

  summary(h) {
    const st = h.status || {}
    const p = st.probe
    if (!st.checked) return `<span class="dim">${esc(this.t('never'))}</span>`
    if (!st.online) {
      if (st.off) return `<span class="dim">${esc(this.t('off'))}, ${esc(this.when(st.off))}</span>`
      const why = st.error ? this.tr.err[st.error] || st.error : this.t('offline')
      return `<span class="ftl-err">${esc(why)}</span>${st.lastOnline ? ` <span class="dim">${esc(this.t('since', { when: this.when(st.lastOnline) }))}</span>` : ''}`
    }
    const bits = []
    if (p?.os) bits.push(esc(p.pve ? 'Proxmox VE ' + p.pve : p.os))
    if (p?.uptimeSec) bits.push(esc(this.t('uptime')) + ' ' + esc(this.uptime(p.uptimeSec)))
    if (p?.load?.length) bits.push(esc(this.t('load')) + ' ' + p.load.map((x) => x.toFixed(2)).join(' '))
    const badges = []
    if (p?.updates > 0) badges.push(`<span class="ftl-badge warn">${esc(this.t('updates'))}: ${p.updates}${p.security ? ' (' + esc(this.t('security', { n: p.security })) + ')' : ''}</span>`)
    if (h.trouble?.length) badges.push(`<span class="ftl-badge err">${esc(this.t('dk.containers'))}: ${esc(h.trouble.slice(0, 3).map((x) => x.name).join(', '))}${h.trouble.length > 3 ? ' +' + (h.trouble.length - 3) : ''}</span>`)
    if (p?.dsmUpdate) badges.push(`<span class="ftl-badge warn">${esc(p.dsmUpdate)}</span>`)
    for (const r of (p?.raids || []).filter((x) => !x.ok)) badges.push(`<span class="ftl-badge err">${esc(r.name)}: ${esc(r.state)}</span>`)
    if (p?.reboot) badges.push(`<span class="ftl-badge warn">${esc(this.t('rebootNeeded'))}</span>`)
    if (p?.failed?.length) badges.push(`<span class="ftl-badge err">${esc(this.t('failed'))}: ${p.failed.length}</span>`)
    return `<span class="dim">${bits.join(' · ')}</span>${badges.length ? '<span class="ftl-badges">' + badges.join('') + '</span>' : ''}`
  }

  // --- Schlagwörter und Updates auf mehreren Servern ---

  tagBar() {
    const all = [...new Set((this.hosts || []).flatMap((h) => h.tags || []))].sort((a, b) => a.localeCompare(b))
    if (!all.includes(this.tag)) this.tag = ''
    if (!all.length) return ''
    return `<div class="ftl-actions ftl-tags">${['', ...all].map((x) => `<button class="ftl-mini ${x === this.tag ? 'ftl-on' : ''}" aria-pressed="${x === this.tag}" data-tag="${esc(x)}">${esc(x || this.t('up.all'))}</button>`).join('')}</div>`
  }

  wireTags() {
    this.querySelectorAll('[data-tag]').forEach((b) =>
      b.addEventListener('click', () => {
        this.tag = b.dataset.tag
        this.pick = null
        this.render()
      }),
    )
  }

  tagged() {
    return (this.hosts || []).filter((h) => !this.tag || (h.tags || []).includes(this.tag))
  }

  async loadBatch() {
    clearTimeout(this.batchTimer)
    const before = this.batch
    try {
      this.batch = await this.ferrumnix.get('/batch')
    } catch (err) {
      this.error = this.errText(err)
    }
    if (this._path !== 'updates') return
    if (before?.running && !this.batch?.running) {
      this.pick = null
      await this.load(true)
    } else this.render()
    if (this.batch?.running && this.isConnected) this.batchTimer = setTimeout(() => this.loadBatch(), 2000)
  }

  renderUpdates() {
    const list = this.tagged().filter((h) => h.status?.probe?.pkg)
    const can = (h) => h.status.online && h.status.probe.pkg !== 'dsm'
    const picked = (h) => can(h) && (this.pick ? this.pick.has(h.id) : h.status.probe.updates > 0)
    const chosen = list.filter(picked)
    const b = this.batch
    const cls = { ok: 'ok', failed: 'error', running: 'warning' }
    this.innerHTML = `${this.styles()}
      <p class="ftl-back"><a href="/x/linux" data-act="back">${esc(this.t('back'))}</a></p>
      <div class="card ftl-detail">
        <strong class="ftl-big">${esc(this.t('up.title'))}</strong>
        <p class="dim ftl-small">${esc(this.t('up.hint'))}</p>
        ${this.error ? `<p class="error">${esc(this.error)}</p>` : ''}
        ${b ? `<div class="ftl-batch"><div class="ftl-actions"><strong>${esc(this.t(b.action))}</strong><span class="dim ftl-small">${esc(this.when(b.started))}${b.auto ? ' · ' + esc(this.t('up.auto')) : ''}</span>${b.running ? `<button class="ftl-mini" data-act="stop" ${b.stop ? 'disabled' : ''}>${esc(this.t(b.stop ? 'up.stopping' : 'up.stop'))}</button>` : ''}</div>
          ${this.table(null, b.items.map((x) => [`<a href="/x/linux/hosts/${encodeURIComponent(x.host)}" data-open="${esc(x.host)}" data-run="${esc(x.run || '')}">${esc(this.hostById(x.host)?.name || x.host)}</a>`, this.state(cls[x.state] || '', this.t('up.st.' + x.state)), x.error ? `<span class="ftl-err">${esc(this.tr.err[x.error] || x.error)}</span>` : '']))}</div>` : ''}
        ${this.tagBar()}
        ${list.some((h) => h.status.probe.updates > 0 || h.status.probe.dsmUpdate) ? '' : `<p class="dim">${esc(this.t('up.none'))}</p>`}
        <div class="ftl-form ftl-tile">${list
          .map((h) => {
            const p = h.status.probe
            return `<label class="ftl-check"><input type="checkbox" data-pick="${esc(h.id)}" ${picked(h) ? 'checked' : ''} ${can(h) && !b?.running ? '' : 'disabled'}> <span class="ftl-dot ${esc(h.level)}"></span><span class="ftl-limit">${esc(h.name)}</span><span class="dim ftl-small">${esc(!h.status.online ? this.t('offline') : p.pkg === 'dsm' ? (p.updates || p.dsmUpdate ? this.t('up.dsm') : this.t('noUpdates')) : p.updates ? this.t('up.count', { n: p.updates }) + (p.security ? ', ' + this.t('up.sec', { n: p.security }) : '') : this.t('noUpdates'))}${h.updates?.snapshot && can(h) ? ' · ' + esc(this.t('pl.snapTitle')) : ''}</span></label>`
          })
          .join('')}</div>
        <div class="ftl-actions">
          <button class="accent" data-batch="upgrade" ${chosen.length && !b?.running ? '' : 'disabled'}>${esc(this.t('up.install', { n: chosen.length }))}</button>
          <button data-batch="refresh" ${chosen.length && !b?.running ? '' : 'disabled'}>${esc(this.t('up.search', { n: chosen.length }))}</button>
        </div>
      </div>`
    this.wireTags()
    this.querySelector('[data-act="back"]').addEventListener('click', (e) => (e.preventDefault(), this.go('')))
    this.querySelector('[data-act="stop"]')?.addEventListener('click', async () => {
      try {
        await this.ferrumnix.api('DELETE', '/batch')
      } catch (err) {
        this.error = this.errText(err)
      }
      this.loadBatch()
    })
    this.querySelectorAll('[data-open]').forEach((a) => a.addEventListener('click', (e) => (e.preventDefault(), this.openRun(a.dataset.open, a.dataset.run))))
    this.querySelectorAll('[data-pick]').forEach((c) =>
      c.addEventListener('change', () => {
        this.pick = new Set([...this.querySelectorAll('[data-pick]:checked')].map((x) => x.dataset.pick))
        this.render()
      }),
    )
    this.querySelectorAll('[data-batch]').forEach((x) =>
      x.addEventListener('click', async () => {
        const action = x.dataset.batch
        if (action === 'upgrade' && !(await this.ferrumnix.confirm(this.t('up.confirm'), { details: chosen.map((h) => h.name).join(', ') }))) return
        this.error = ''
        try {
          this.batch = await this.ferrumnix.post('/batch', { hosts: chosen.map((h) => h.id), action })
        } catch (err) {
          this.error = this.errText(err)
        }
        this.render()
        this.loadBatch()
      }),
    )
  }

  // openRun öffnet einen Server und zeigt dort die Ausgabe seines Laufs aus der Reihe.
  async openRun(host, id) {
    this.go('hosts/' + host)
    if (!id) return
    try {
      const run = await this.ferrumnix.get('/runs/' + id)
      if (this._path !== 'hosts/' + host) return
      this.run = run
      this.render()
      this.pollRun()
    } catch {
      // Die Ausgabe gibt es nach einem Neustart des Plugins nicht mehr.
    }
  }

  async loadGuests() {
    try {
      this.guests = await this.ferrumnix.get('/guests')
    } catch {
      this.guests = []
    }
    // Eine begonnene Eingabe nicht überschreiben.
    if (this.tab() === 'updates' && !this.querySelector('[data-plan]')?.dataset.touched) this.render()
  }

  updatesHTML(h) {
    const u = h.updates || {}
    const p = h.status?.probe
    if (p?.pkg === 'dsm') return `<p class="dim">${esc(this.t('pl.dsm'))}</p>`
    const value = (n, g) => `${n.host}|${g.type}|${g.id}`
    const now = u.guestId ? `${u.node}|${u.guestType}|${u.guestId}` : ''
    const short = String(p?.hostname || h.name).split('.')[0].toLowerCase()
    const nodes = (this.guests || []).filter((n) => n.host !== h.id)
    let guess = ''
    if (!now) for (const n of nodes) for (const g of n.guests) if (!guess && g.name?.split('.')[0].toLowerCase() === short) guess = value(n, g)
    const known = nodes.some((n) => n.guests.some((g) => value(n, g) === now))
    return `<form class="ftl-form ftl-tile" data-plan>
      ${this.h3(this.t('pl.autoTitle'))}
      <p class="dim ftl-small">${esc(this.t('pl.hint'))}</p>
      <label class="ftl-check"><input type="checkbox" name="auto" ${u.auto ? 'checked' : ''}> ${esc(this.t('pl.auto'))}</label>
      <div class="ftl-actions ftl-in"><label class="ftl-check">${esc(this.t('pl.from'))} <input type="time" name="from" value="${esc(u.from || '02:00')}"></label><label class="ftl-check">${esc(this.t('pl.to'))} <input type="time" name="to" value="${esc(u.to || '05:00')}"></label></div>
      <div class="ftl-in"><span class="dim ftl-small">${esc(this.t('pl.days'))}</span>${this.dayBoxes(u.days)}</div>
      <label class="ftl-check ftl-in"><input type="checkbox" name="reboot" ${u.reboot ? 'checked' : ''}> ${esc(this.t('pl.reboot'))}</label>
      ${h.status?.autoTried ? `<p class="dim ftl-small ftl-in">${esc(this.t('pl.tz', { when: this.when(h.status.autoTried) }))}</p>` : ''}
      ${this.h3(this.t('pl.snapTitle'))}
      <p class="dim ftl-small">${esc(this.t('pl.snapHint'))}</p>
      ${this.guests === null ? `<p class="dim ftl-small">${esc(this.t('loading'))}</p>` : !nodes.length && !now ? `<p class="dim ftl-small">${esc(this.t('pl.noNode'))}</p>` : `
      <label class="ftl-check"><input type="checkbox" name="snapshot" ${u.snapshot ? 'checked' : ''}> ${esc(this.t('pl.snap'))}</label>
      <label class="ftl-in">${esc(this.t('pl.guest'))}<select name="guest"><option value="">${esc(this.t('pl.choose'))}</option>
        ${now && !known ? `<option value="${esc(now)}" selected>${esc(u.node + ': ' + u.guestId)}</option>` : ''}
        ${nodes.map((n) => `<optgroup label="${esc(n.name)}${n.error ? ' (' + esc(this.tr.err[n.error] || n.error) + ')' : ''}">${n.guests.map((g) => `<option value="${esc(value(n, g))}" ${value(n, g) === (now || guess) ? 'selected' : ''}>${esc(g.id + ' ' + g.name)}${value(n, g) === guess ? ' (' + esc(this.t('pl.guess')) + ')' : ''}</option>`).join('')}</optgroup>`).join('')}</select></label>
      <label class="ftl-check ftl-in">${esc(this.t('pl.keep'))} <input type="number" name="keep" min="1" max="10" value="${u.keep || 3}"> ${esc(this.t('pl.keep2'))}</label>`}
      <div class="ftl-actions"><button type="submit" class="accent" ${this.guests === null ? 'disabled' : ''}>${esc(this.t('save'))}</button><span class="dim ftl-small" data-saved></span></div>
    </form>`
  }

  renderList() {
    const list = this.tagged()
    const any = (this.hosts || []).length > 0
    this.innerHTML = `${this.styles()}
      <div class="ftl-bar-top">
        <button class="accent" data-act="add">${esc(this.t('add'))}</button>
        ${any ? `<button data-act="all" ${this.checking ? 'disabled' : ''}>${esc(this.t('refreshAll'))}</button><button data-act="updates">${esc(this.t('up.open'))}</button>` : ''}
      </div>
      ${this.tagBar()}
      ${this.error ? `<p class="error">${esc(this.error)}</p>` : ''}
      ${this.hosts === null ? '' : !any ? `<div class="card ftl-empty dim">${esc(this.t('none'))}</div>` : ''}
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
              ${h.tags?.length ? `<span class="ftl-badges">${h.tags.map((x) => `<span class="ftl-badge">${esc(x)}</span>`).join('')}</span>` : ''}
              ${h.status?.online ? mem + disk : ''}
            </a>`
          })
          .join('')}
      </div>`
    this.querySelector('[data-act="add"]')?.addEventListener('click', () => this.go('add'))
    this.wireTags()
    this.querySelector('[data-act="updates"]')?.addEventListener('click', () => this.go('updates'))
    this.querySelector('[data-act="all"]')?.addEventListener('click', async () => {
      this.error = ''
      this.checking = true
      this.render()
      try {
        await this.ferrumnix.post('/check')
      } catch (err) {
        this.error = this.errText(err)
      }
      this.checking = false
      await this.load(true)
    })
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
    const tab = this.tab()
    const canAct = st.online && p
    const run = this.run
    const apt = p?.pkg === 'apt'
    const dsm = p?.pkg === 'dsm'
    const tabs = ['overview', 'updates', 'history', 'hardware', 'processes', 'services', ...(p?.docker ? ['docker'] : []), ...(p?.pve ? ['proxmox'] : []), ...(p?.dsm ? ['dsm'] : []), 'terminal', 'alerts', 'tile']
    const scroll = ['.ftl-tabs', '.ftl-views'].map((x) => this.querySelector(x)?.scrollLeft || 0)
    this.innerHTML = `${this.styles()}
      <p class="ftl-back"><a href="/x/linux" data-act="back">${esc(this.t('back'))}</a></p>
      <div class="card ftl-detail">
        <div class="ftl-head"><span class="ftl-dot ${esc(h.level)}"></span><strong class="ftl-big">${esc(h.name)}</strong><span class="dim ftl-mono">${esc(h.user)}@${esc(h.address)}:${h.port}</span></div>
        <p class="dim ftl-small">${st.checked ? esc(this.t('checked', { when: this.when(st.checked) })) : esc(this.t('never'))}${st.updatesChecked ? ' · ' + esc(this.t('counted', { when: this.when(st.updatesChecked) })) : ''}${!st.online && st.checked ? ' · <span class="ftl-err">' + esc(this.tr.err[st.error] || this.t('offline')) + '</span>' : ''}</p>
        <div class="ftl-tabs">${tabs.map((x) => `<button data-tab="${x}" class="${x === tab ? 'on' : ''}" ${x === tab ? 'aria-current="page"' : ''}>${esc(this.t('tab.' + x))}</button>`).join('')}</div>
        ${tab !== 'overview' ? '' : `<div class="ftl-actions">
          <button data-act="check">${esc(this.t('check'))}</button>
          ${dsm ? '' : `<button data-act="refresh" ${canAct ? '' : 'disabled'}>${esc(this.t('refresh'))}</button>
          <button data-act="upgrade" ${canAct ? '' : 'disabled'}>${esc(this.t('upgrade'))}</button>`}
          ${apt ? `<button data-act="autoremove" ${canAct ? '' : 'disabled'}>${esc(p.removable?.length ? this.t('autoremoveN', { n: p.removable.length }) : this.t('autoremove'))}</button>` : ''}
          <button data-act="reboot" ${canAct ? '' : 'disabled'}>${esc(this.t('reboot'))}</button>
          <button data-act="shutdown" ${canAct ? '' : 'disabled'}>${esc(this.t('shutdown'))}</button>
        </div>`}
        ${canAct && !p.sudo && h.user !== 'root' && (h.auth !== 'password' || st.noSudo) && st.updatesChecked && !['tile', 'alerts', 'history', 'updates', 'terminal'].includes(tab) ? `<p class="dim ftl-small">${esc(this.t(h.auth === 'password' ? 'sudoDenied' : 'noSudo'))}. ${esc(this.t('sudoHint', { user: h.user }))}</p>` : ''}
        ${this.error ? `<p class="error">${esc(this.error)}</p>` : ''}
        ${run ? `<div class="ftl-run"><div class="ftl-small"><strong>${esc(this.runTitle(run))}</strong> · ${esc(run.running ? this.t('running') : run.lost ? this.t(run.own ? 'dk.ownNote' : 'lost') : run.ok ? this.t('done') : this.t('failedRun'))}${run.own && run.running ? ' · ' + esc(this.t('dk.ownNote')) : ''}${run.error ? ' · ' + esc(this.tr.err[run.error] || run.error) : ''}</div><pre class="ftl-out ftl-run-out">${esc(run.output)}</pre></div>` : ''}
        ${tab === 'overview' ? this.overviewHTML(p, h) : tab === 'tile' ? this.tileHTML(h) : tab === 'alerts' ? this.alertsHTML(h) : tab === 'updates' ? this.updatesHTML(h) : tab === 'terminal' ? this.terminalHTML(h) : this.partHTML(tab, h)}
        ${tab === 'overview' ? `<div class="ftl-actions ftl-last"><button data-act="edit">${esc(this.t('edit'))}</button><button data-act="remove">${esc(this.t('remove'))}</button></div>` : ''}
      </div>`
    ;['.ftl-tabs', '.ftl-views'].forEach((sel, i) => {
      const row = this.querySelector(sel)
      if (!row) return
      row.scrollLeft = scroll[i]
      const on = row.querySelector('.on')?.getBoundingClientRect()
      const box = row.getBoundingClientRect()
      if (on && on.right > box.right) row.scrollLeft += on.right - box.right + 24
      else if (on && on.left < box.left) row.scrollLeft -= box.left - on.left + 24
    })
    this.querySelectorAll('[data-tab]').forEach((b) => b.addEventListener('click', () => this.go('hosts/' + h.id + (b.dataset.tab === 'overview' ? '' : '/' + b.dataset.tab))))
    this.wirePart(h)
    this.wireTerminal(h)
    const on = (act, fn) => this.querySelector(`[data-act="${act}"]`)?.addEventListener('click', fn)
    on('back', (e) => (e.preventDefault(), this.go('')))
    on('check', () => this.check(h))
    on('refresh', () => this.action(h, 'refresh'))
    on('upgrade', async () => {
      if (await this.ferrumnix.confirm(this.t('confirmUpgrade', { name: h.name }) + (h.updates?.snapshot ? ' ' + this.t('confirmSnap') : ''))) this.action(h, 'upgrade')
    })
    on('autoremove', async () => {
      const list = p.removable || []
      if (await this.ferrumnix.confirm(this.t('confirmAutoremove', { name: h.name }), { details: list.slice(0, 40).join(', ') + (list.length > 40 ? ' ...' : '') })) this.action(h, 'autoremove')
    })
    on('reboot', () => this.powerAction(h, 'reboot', 'confirmReboot'))
    on('shutdown', () => this.powerAction(h, 'shutdown', 'confirmShutdown'))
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
    const out = this.querySelector('.ftl-run-out')
    if (out) out.scrollTop = out.scrollHeight
  }

  // runsCore: auf diesem Gerät laufen FerrumNix oder dieses Plugin.
  runsCore(h) {
    return !!h?.status?.probe?.ownProjects?.length
  }

  // powerAction fragt vor Neustart und Herunterfahren nach dem Namen und sagt, was mit ausgeht.
  async powerAction(h, action, ask) {
    const guest = this.hosts?.find((x) => x.updates?.node === h.id && this.runsCore(x))
    const up = h.status?.probe?.guestsUp
    // Erst die Warnung, dann der Name: das Feld für den Namen hat nur Platz für eine kurze Frage.
    const more = [action === 'shutdown' ? this.t('confirmOff') : '', this.runsCore(h) ? this.t('confirmOwn') : guest ? this.t('confirmOwnGuest', { name: guest.name }) : '', up ? this.t('confirmGuests', { n: up }) : '']
    if (!(await this.ferrumnix.confirm(this.t(ask, { name: h.name }), { danger: true, details: more.filter(Boolean).join(' ') }))) return
    const typed = await this.ferrumnix.ask(this.t('confirmType', { name: h.name }), '')
    if (typed === null || typed === undefined) return
    if (typed.trim() === h.name) return this.action(h, action)
    this.error = this.t('wrongName')
    this.render()
  }

  // --- Bereiche eines Geräts ---

  overviewHTML(p, h) {
    if (!p) return ''
    const facts = []
    facts.push([this.t('os'), esc(p.os || p.osId || '') + (p.pve ? ` <span class="ftl-badge">Proxmox VE ${esc(p.pve)}</span>` : '')])
    facts.push([this.t('kernel'), esc(`${p.kernel} (${p.arch})`)])
    facts.push([this.t('uptime'), esc(this.uptime(p.uptimeSec))])
    facts.push([this.t('load'), esc((p.load || []).map((x) => x.toFixed(2)).join(' ') + (p.cpus ? ` / ${p.cpus} CPU` : ''))])
    if (p.cpuPct !== undefined) facts.push([this.t('proc.cpu'), this.bar(p.cpuPct, 100)])
    if (p.memTotal) facts.push([this.t('memory'), this.bar(p.memTotal - p.memAvail, p.memTotal) + ` <span class="dim">${bytes(p.memTotal - p.memAvail)} / ${bytes(p.memTotal)}</span>`])
    if (p.swapTotal) facts.push([this.t('swap'), this.bar(p.swapTotal - p.swapFree, p.swapTotal)])
    facts.push([this.t('updates'), p.dsmUpdate ? `<span class="ftl-badge warn">${esc(p.dsmUpdate)}</span> <span class="dim">${esc(this.t('notTracked'))}</span>` : p.updates > 0 ? `${p.updates}${p.security ? ' (' + esc(this.t('security', { n: p.security })) + ')' : ''}` : esc(this.t('noUpdates'))])
    if (p.reboot) facts.push(['', `<span class="ftl-badge warn">${esc(this.t('rebootNeeded'))}</span>`])
    if (p.containersTotal) facts.push([this.t('dk.containers'), esc(this.t('of', { n: p.containersUp || 0, m: p.containersTotal })) + (h.trouble || []).map((x) => ` <span class="ftl-badge err">${esc(x.name)}: ${esc(this.t('dk.bad.' + x.bad))}</span>`).join('')])
    if (p.failed?.length) facts.push([this.t('failed'), p.failed.map((u) => `<a class="ftl-err" href="/x/linux/hosts/${encodeURIComponent(h.id)}/services/units" data-goto-unit="${esc(u)}">${esc(u)}</a>`).join(' ')])
    const row = (name, used, total) => `<div class="ftl-row"><span class="ftl-lbl ftl-mono" title="${esc(name)}">${esc(name)}</span>${this.bar(used, total)} <span class="dim">${esc(this.t('freeOf', { free: bytes(total - used), total: bytes(total) }))}</span></div>`
    const disks = (p.disks || []).map((d) => `<div class="ftl-row"><span class="ftl-lbl ftl-mono" title="${esc(d.mount)}">${esc(d.mount)}</span>${this.bar(d.used, d.total)} <span class="dim">${esc(this.t('freeOf', { free: bytes(d.free), total: bytes(d.total) }))}</span></div>`).join('')
    const raids = (p.raids || []).map((r) => `<div class="ftl-row"><span class="ftl-dot ${r.ok ? 'ok' : 'error'}"></span><strong class="ftl-mono">${esc(r.name)}</strong><span class="dim">${esc(r.level)}</span><span class="${r.ok ? '' : 'ftl-err'}">${esc(r.ok ? this.t('raidOk') : this.t('raidBad', { s: r.state }))}</span></div>${r.total ? row(r.name, r.used, r.total) : ''}`).join('')
    return `<div class="ftl-over"><dl class="ftl-facts">${facts.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${v}</dd>`).join('')}</dl>
      ${disks ? `<h3 class="ftl-h3">${esc(this.t('disks'))}</h3>${disks}` : ''}
      ${raids ? `<h3 class="ftl-h3">${esc(this.t('raid'))}</h3>${raids}` : ''}</div>`
  }

  partHTML(tab, h) {
    const part = this.current()
    const ranges = tab === 'history' ? ['day', 'week', 'month', 'year'].map((r) => `<button class="${r === this.range ? 'ftl-on' : ''}" data-range="${r}">${esc(this.t('hi.' + r))}</button>`).join('') : ''
    const d = part?.data
    const views = d ? this.views(tab, d, h) : []
    const view = d ? this.view(tab, d, h) : ''
    const base = `/x/linux/hosts/${encodeURIComponent(h.id)}/${tab}`
    const nav = views.length < 2 ? '' : `<nav class="ftl-views" aria-label="${esc(this.t('vw.label'))}">${views.map(([k, n, kind], i) => `<a href="${base}${i ? '/' + k : ''}" data-view="${i ? k : ''}" ${k === view ? 'class="on" aria-current="page"' : ''}>${esc(this.t('vw.' + k))}${n ? ` <span class="ftl-count ${kind || ''}">${n}</span>` : ''}</a>`).join('')}</nav>`
    const head = `<div class="ftl-actions ftl-sec">${ranges}${nav}${part?.loading && !nav ? `<span class="dim ftl-small">${esc(this.t('loading'))}</span>` : ''}<button class="${nav ? 'ftl-mini' : ''}" data-act="reload" ${part?.loading ? 'disabled' : ''}>${esc(this.t('reload'))}</button></div>`
    if (part?.error) return head + `<p class="error">${esc(part.error)}</p>`
    if (!d) return head
    return head + this[tab + 'HTML'](d, h, view)
  }

  h3(text) {
    return `<h3 class="ftl-h3">${esc(text)}</h3>`
  }

  table(heads, rows) {
    if (!rows.length) return `<p class="dim">${esc(this.t('noData'))}</p>`
    return `<div class="ftl-tw"><table class="ftl-table">${heads ? `<thead><tr>${heads.map((x) => `<th>${esc(x)}</th>`).join('')}</tr></thead>` : ''}<tbody>${rows.map((r) => `<tr>${r.map((c) => `<td>${c}</td>`).join('')}</tr>`).join('')}</tbody></table></div>`
  }

  // doBtn ist ein Knopf, der eine Aktion startet; ask ist der Schlüssel der Rückfrage.
  doBtn(label, req, ask = '', vars = {}) {
    const blocked = this.run?.running
    return `<button class="ftl-mini" ${blocked ? 'disabled' : ''} data-do="${esc(JSON.stringify(req))}" ${ask ? `data-ask="${esc(this.t(ask, vars))}"` : ''}>${esc(label)}</button>`
  }

  state(cls, text) {
    return `<span class="ftl-state"><span class="ftl-dot ${cls}"></span>${esc(text)}</span>`
  }

  // healthHTML zeigt den letzten Befund der Laufwerke und Pools (aus dem Zustand des Geräts).
  healthHTML(h) {
    const x = h.status?.health
    const cls = { ok: 'ok', warning: 'warning', error: 'error' }
    const n = (v) => Number(v).toLocaleString(this.ferrumnix?.lang || undefined)
    const facts = (d) =>
      [d.temp ? d.temp + ' °C' : '', d.hours ? this.t('he.hours', { n: n(d.hours) }) : '', d.wear ? this.t('he.wear', { n: d.wear }) : '',
        ...[['realloc', d.reallocated], ['pending', d.pending], ['uncorr', d.uncorrectable], ['media', d.mediaErrors]].map(([k, v]) => (v ? this.t('he.' + k, { n: n(v) }) : ''))].filter(Boolean).join(', ')
    const rows = (x?.drives || []).map((d) => [this.state(cls[d.state] || '', d.dev), esc(d.model), esc(this.t('he.' + d.state)), `<span class="dim">${esc(facts(d))}</span>`])
    for (const p of x?.pools || []) rows.push([this.state(p.ok ? 'ok' : 'warning', p.name), p.kind === 'zfs' ? 'ZFS' : 'BTRFS', esc(p.errors ? this.t('he.poolErr', { n: n(p.errors) }) : p.ok ? this.t('he.ok') : p.state), `<span class="dim">${esc(p.detail)}</span>`])
    return `${this.h3(this.t('he.title'))}
      <div class="ftl-actions"><button class="ftl-mini" data-act="health" ${this.healthBusy ? 'disabled' : ''}>${esc(this.t('he.check'))}</button><span class="dim ftl-small">${esc(x ? this.t('he.checked', { when: this.when(x.checked) }) : this.t('he.never'))}</span></div>
      ${this.healthError ? `<p class="error">${esc(this.healthError)}</p>` : ''}
      ${x?.noSmart ? `<p class="dim ftl-small">${esc(this.t('he.noSmart'))}</p>` : x && !x.drives.length ? `<p class="dim ftl-small">${esc(this.t('he.noneFound'))}</p>` : ''}
      ${rows.length ? this.table(null, rows) : ''}`
  }

  // --- Verlauf ---

  // charts baut die Diagramme aus der Antwort: je Messgröße eines, nie zwei Maßstäbe in einem.
  charts(d) {
    const s = d.series
    const pct = (v) => Math.round(v) + ' %'
    const list = []
    if (s.cpu) list.push({ id: 'cpu', title: this.t('hi.cpu'), fmt: pct, max: 100, lines: [['', s.cpu]] })
    if (s.mem) list.push({ id: 'mem', title: this.t('hi.mem'), fmt: pct, max: 100, lines: s.swap?.some((v) => v > 0) ? [[this.t('hi.mem'), s.mem], [this.t('hi.swap'), s.swap]] : [['', s.mem]] })
    if (s.load) list.push({ id: 'load', title: this.t('hi.load'), fmt: (v) => v.toLocaleString(this.ferrumnix?.lang || undefined, { maximumFractionDigits: 2 }), lines: [['', s.load]] })
    if (s.rx) list.push({ id: 'net', title: this.t('hi.net'), fmt: (v) => bytes(v) + '/s', base: 1024, lines: [[this.t('hi.rx'), s.rx], [this.t('hi.tx'), s.tx]] })
    // Feste Reihenfolge nach Namen, damit eine Platte ihre Farbe behält.
    const disks = Object.keys(s).filter((k) => k.startsWith('disk:')).sort()
    if (disks.length) list.push({ id: 'disks', title: this.t('hi.disks'), fmt: pct, max: 100, lines: disks.slice(0, 4).map((k) => [k.slice(5), s[k]]), more: Math.max(0, disks.length - 4) })
    return list
  }

  historyHTML(d) {
    const list = this.charts(d)
    return list.length ? `<div class="ftl-charts">${list.map((c) => this.chartHTML(c, d)).join('')}</div>` : `<p class="dim">${esc(this.t('hi.empty'))}</p>`
  }

  chartHTML(c, d) {
    const W = 520
    const H = 150
    const top = c.max || niceMax(Math.max(0, ...c.lines.flatMap(([, v]) => v.filter((x) => x !== null))), c.base)
    const x = (i) => (d.count > 1 ? (i / (d.count - 1)) * W : 0)
    const y = (v) => H - (Math.min(v, top) / top) * H
    const path = (v) => {
      let out = ''
      let open = false
      v.forEach((p, i) => {
        if (p === null) return (open = false)
        // Ein einzelner Wert zwischen Lücken wird ein Punkt (runde Enden zeichnen ihn).
        out += (open ? 'L' : 'M') + x(i).toFixed(1) + ' ' + y(p).toFixed(1) + (open || (v[i + 1] ?? null) !== null ? '' : 'h0.1')
        open = true
      })
      return out
    }
    const stat = (v) => {
      const has = v.filter((p) => p !== null)
      return has.length ? this.t('hi.stats', { now: c.fmt(has.at(-1)), avg: c.fmt(has.reduce((a, b) => a + b, 0) / has.length), max: c.fmt(Math.max(...has)) }) : ''
    }
    const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => this.tickText(d, Math.round(f * (d.count - 1))))
    return `<figure class="ftl-chart" data-chart="${c.id}">
      <figcaption><strong>${esc(c.title)}</strong>${c.lines.map(([name, v], i) => `<span class="ftl-key-row">${name ? `<i class="ftl-s${i + 1}"></i><span>${esc(name)}</span>` : ''}<span class="dim">${esc(stat(v))}</span></span>`).join('')}</figcaption>
      <div class="ftl-plot">
        <div class="ftl-y"><span>${esc(c.fmt(top))}</span><span>${esc(c.fmt(top / 2))}</span><span>${esc(c.fmt(0))}</span></div>
        <div class="ftl-canvas">
          <svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${esc(c.title)}">
            ${[0, 0.5, 1].map((f) => `<line class="ftl-grid" x1="0" x2="${W}" y1="${f * H}" y2="${f * H}"/>`).join('')}
            ${c.lines.map(([, v], i) => `<path class="ftl-line ftl-l${i + 1}" d="${path(v)}"/>`).join('')}
          </svg>
          <div class="ftl-cross" hidden></div><div class="ftl-tip" hidden></div>
        </div>
      </div>
      <div class="ftl-x">${ticks.map((x) => `<span>${esc(x)}</span>`).join('')}</div>
      ${c.more ? `<p class="dim ftl-small">${esc(this.t('hi.more', { n: c.more }))}</p>` : ''}
    </figure>`
  }

  tickText(d, i, full = false) {
    const at = new Date((d.from + i * d.step) * 1000)
    const lang = this.ferrumnix?.lang || undefined
    if (full) return d.step >= 86400 ? at.toLocaleDateString(lang, { dateStyle: 'medium' }) : at.toLocaleString(lang, { dateStyle: 'short', timeStyle: 'short' })
    if (this.range === 'day') return at.toLocaleTimeString(lang, { hour: '2-digit', minute: '2-digit' })
    return at.toLocaleDateString(lang, this.range === 'year' ? { month: 'short', year: '2-digit' } : { day: 'numeric', month: 'numeric' })
  }

  // wireCharts: Zeiger oder Finger über einem Diagramm zeigt die Werte dieses Zeitpunkts, in allen
  // Diagrammen zugleich die Linie.
  wireCharts() {
    const d = this.current()?.data
    if (!d || this.tab() !== 'history') return
    const list = this.charts(d)
    const plots = [...this.querySelectorAll('[data-chart]')].map((f) => ({ c: list.find((x) => x.id === f.dataset.chart), box: f.querySelector('.ftl-canvas'), cross: f.querySelector('.ftl-cross'), tip: f.querySelector('.ftl-tip') }))
    const hide = () => plots.forEach((p) => (p.cross.hidden = p.tip.hidden = true))
    for (const p of plots) {
      p.box.addEventListener('pointermove', (e) => {
        const r = p.box.getBoundingClientRect()
        const i = Math.max(0, Math.min(d.count - 1, Math.round(((e.clientX - r.left) / r.width) * (d.count - 1))))
        const left = (i / Math.max(1, d.count - 1)) * 100
        for (const q of plots) {
          q.cross.hidden = false
          q.cross.style.left = left + '%'
          q.tip.hidden = q !== p
        }
        p.tip.innerHTML = `<div class="dim">${esc(this.tickText(d, i, true))}</div>` + p.c.lines.map(([name, v], k) => `<div>${name ? `<i class="ftl-s${k + 1}"></i>` : ''}<strong>${v[i] === null ? '-' : esc(p.c.fmt(v[i]))}</strong> ${esc(name)}</div>`).join('')
        p.tip.style.left = left + '%'
        p.tip.style.transform = left > 55 ? 'translateX(calc(-100% - 10px))' : 'translateX(10px)'
      })
      p.box.addEventListener('pointerleave', hide)
    }
  }

  // --- Hinweise ---

  alertsHTML(h) {
    const a = h.alertsNow
    const tick = (k) => `<label class="ftl-check"><input type="checkbox" name="${k}" ${a[k] ? 'checked' : ''}> ${esc(this.t('al.' + k))}</label>`
    // Immer vier Spalten: Kästchen, Text, Feld, Einheit; ohne Kästchen bleibt die erste leer.
    const limit = (k, def) => `<label class="ftl-check ftl-limits"><input type="checkbox" name="${k}On" ${a[k] ? 'checked' : ''}><span>${esc(this.t('al.' + k))}</span><input type="number" name="${k}" min="50" max="100" value="${a[k] || def}"><span>%</span></label>`
    const num = (k, unit, min, max) => `<label class="ftl-check ftl-limits"><span></span><span>${esc(this.t('al.' + k))}</span><input type="number" name="${k}" min="${min}" max="${max}" value="${a[k]}"><span>${esc(unit)}</span></label>`
    // Eigene Grenzen je Laufwerk, erkannt an der Seriennummer wie auf dem Server (Drive.key).
    const drives = (h.status?.health?.drives || []).map((d) => {
      const key = driveKey(d)
      return `<label class="ftl-check ftl-limits"><span></span><span>${esc([d.dev, d.model].filter(Boolean).join(', '))}${d.temp ? ` <span class="dim">${esc(this.t('al.now', { n: d.temp }))}</span>` : ''}</span><input type="number" data-drive="${esc(key)}" min="30" max="110" placeholder="${d.dev.startsWith('nvme') ? a.hotNvme : a.hotHdd}" value="${a.drives?.[key] || ''}"><span>°C</span></label>`
    })
    return `<form class="ftl-form ftl-tile" data-alerts>
      <p class="dim ftl-small">${esc(this.t('al.hint'))}</p>
      ${tick('down')}${tick('services')}${tick('health')}<label class="ftl-check"><input type="checkbox" name="updates" ${a.updatesOff ? '' : 'checked'}> ${esc(this.t('al.updates'))}</label>${h.status?.probe?.docker ? tick('images') + `<label class="ftl-check"><input type="checkbox" name="containers" ${a.containersOff ? '' : 'checked'}> ${esc(this.t('al.containers'))}</label>` : ''}${limit('disk', 90)}${limit('cpu', 90)}${limit('memory', 90)}
      <label class="ftl-check ftl-limits"><span></span><span>${esc(this.t('al.minutes'))}</span><input type="number" name="minutes" min="1" max="240" value="${a.minutes}"><span>${esc(this.t('al.min'))}</span></label>
      <label class="ftl-check"><input type="checkbox" name="hot" ${a.hotOff ? '' : 'checked'}> ${esc(this.t('al.hot'))}</label>
      ${num('hotHdd', '°C', 30, 110)}${num('hotNvme', '°C', 30, 110)}${num('hotMinutes', this.t('al.min'), 1, 1440)}
      ${drives.length ? `<p class="ftl-small"><strong>${esc(this.t('al.drives'))}</strong><br><span class="dim">${esc(this.t('al.drivesHint'))}</span></p>${drives.join('')}` : ''}
      <label class="ftl-check"><input type="checkbox" name="all"> ${esc(this.t('al.all'))}</label>
      <div class="ftl-actions"><button type="submit" class="accent">${esc(this.t('save'))}</button><span class="dim ftl-small" data-saved></span></div>
    </form>`
  }

  hardwareHTML(d, h, view) {
    const f = []
    const add = (k, v) => v && f.push([this.t('hw.' + k), v])
    add('product', esc([d.vendor, d.product].filter(Boolean).join(' ')))
    add('board', esc(d.board))
    add('bios', esc(d.bios))
    add('virt', d.virt && d.virt !== 'none' ? esc(d.virt) : '')
    add('cpu', esc(d.cpu) + `<span class="dim">${d.sockets > 1 ? d.sockets + ' x, ' : ''}${esc(this.t('hw.cores', { c: d.cores, t: d.threads }))}${d.maxMhz ? ', ' + (d.maxMhz / 1000).toFixed(1) + ' GHz' : ''}</span>`)
    add('memory', d.memory ? esc(bytes(d.memory)) : '')
    if (view === 'drives') return (d.disks.length ? this.table(null, d.disks.map((x) => [`<span class="ftl-mono">${esc(x.name)}</span>`, esc(x.model), esc(this.t('hw.' + x.kind)), esc(bytes(x.size))])) : '') + this.healthHTML(h)
    if (view === 'net') return this.table(null, d.nets.map((x) => [this.state(x.up ? 'ok' : '', x.name), x.addrs.length ? x.addrs.map(esc).join('<br>') : `<span class="dim">${x.up ? '' : esc(this.t('hw.down'))}</span>`, x.speed ? (x.speed >= 1000 ? x.speed / 1000 + ' Gbit/s' : x.speed + ' Mbit/s') : '', `<span class="ftl-mono dim">${esc(x.mac)}</span>`]))
    if (view === 'cards') return `<ul class="ftl-ul">${d.pci.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>`
    return `<dl class="ftl-facts">${f.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${v}</dd>`).join('')}</dl>
      ${d.temps.length ? this.h3(this.t('hw.temps')) + this.table(null, d.temps.map((x) => [esc(x.name), esc(x.value.toFixed(0)) + ' °C'])) : ''}`
  }

  processesHTML(d) {
    const key = this.procSort === 'cpu' ? 'cpu' : 'memory'
    const list = d.items.slice().sort((a, b) => b[key] - a[key]).slice(0, 50)
    return `<p class="dim ftl-small">${esc(this.t('proc.total', { n: d.total }))}</p>
      <div class="ftl-actions"><button class="ftl-mini ${key === 'cpu' ? 'ftl-on' : ''}" data-sort="cpu">${esc(this.t('proc.byCpu'))}</button><button class="ftl-mini ${key === 'memory' ? 'ftl-on' : ''}" data-sort="memory">${esc(this.t('proc.byMem'))}</button></div>
      ${this.table(['PID', this.t('proc.user'), this.t('proc.cpu'), this.t('proc.mem'), this.t('proc.age'), this.t('proc.cmd')],
        list.map((x) => [x.pid, esc(x.user), x.cpu.toFixed(1) + ' %', esc(bytes(x.memory)), esc(this.uptime(x.ageSec)), `<span class="ftl-mono ftl-cmd" title="${esc(x.command)}">${esc(x.command)}</span>`]))}`
  }

  unitHTML(sub) {
    const wait = this.subState(sub)
    if (wait) return wait
    const u = sub.data
    return `<div class="ftl-sub">${this.h3(this.t('svc.unitStatus'))}<pre class="ftl-out">${esc(u.status)}</pre>
      ${this.h3(this.t('svc.unitLog'))}${u.noRoot ? `<p class="dim ftl-small ftl-note">${esc(this.t('svc.unitNoRoot'))}</p>` : ''}
      ${!u.log || /^-- No entries --$/m.test(u.log) ? `<p class="dim ftl-small">${esc(this.t('svc.unitEmpty'))}</p>` : `<pre class="ftl-out ftl-log">${esc(u.log)}</pre>`}</div>`
  }

  openUnit(h, unit) {
    if (this.sub?.kind === 'unit' && this.sub.name === unit) {
      this.sub = null
      this.render()
      return Promise.resolve()
    }
    return this.openSub({ kind: 'unit', name: unit }, () => this.ferrumnix.get(`/hosts/${encodeURIComponent(h.id)}/unit?name=${encodeURIComponent(unit)}`))
  }

  servicesHTML(d, h, view) {
    const cls = { active: 'ok', failed: 'error', inactive: '', running: 'ok' }
    if (view === 'units') {
      const list = d.units.slice().sort((a, b) => (b.state === 'failed') - (a.state === 'failed'))
      return `<p class="dim ftl-small ftl-note">${esc(this.t('svc.unitsHint'))}</p><div>${list.map((x) => {
        const open = this.sub?.kind === 'unit' && this.sub.name === x.id
        return `<button type="button" class="ftl-unit" data-unit="${esc(x.id)}" aria-expanded="${open}">${this.state(cls[x.state] ?? '', x.name)}<span class="dim">${esc(x.description)}</span></button>${open ? this.unitHTML(this.sub) : ''}`
      }).join('')}</div>`
    }
    return `<p class="dim ftl-small ftl-note">${esc(this.t('svc.hint'))}</p>
      ${this.table(null, d.versions.map((x) => [`<strong>${esc(x.name)}</strong>`, `<span class="ftl-mono">${esc(x.version)}</span>`, x.state ? this.state(cls[x.state] || '', this.t('svc.' + x.state)) : '']))}`
  }

  // filesHTML ist der Editor für die Dateien eines Projekts. Nicht Gespeichertes steht in
  // this.drafts und übersteht so das Neuzeichnen und den Wechsel der Reiter.
  filesHTML(sub, h) {
    if (sub.error) return `<div class="ftl-sub"><p class="error">${esc(sub.error)}</p></div>`
    if (!sub.data) return `<div class="ftl-sub"><p class="dim">${esc(this.t('loading'))}</p></div>`
    const f = sub.data[sub.i] || sub.data[0]
    if (!f) return ''
    const draft = this.drafts.get(h.id + f.path)
    const names = sub.data.map((x, i) => `<button class="ftl-mini ${x === f ? 'ftl-on' : ''}" data-file="${i}">${esc(x.path.split('/').pop())}${this.drafts.has(h.id + x.path) ? ' *' : ''}</button>`).join('')
    return `<div class="ftl-sub">
      <div class="ftl-actions">${names}</div>
      <p class="dim ftl-small"><span class="ftl-mono">${esc(f.path)}</span>${!f.etag && !f.error ? ' · ' + esc(this.t('dk.fNew')) : ''}</p>
      ${f.error ? `<p class="error">${esc(this.tr.err[f.error] || f.error)}</p>` : `<textarea class="ftl-editor" data-editor spellcheck="false" autocapitalize="off" autocomplete="off" wrap="off" rows="18" aria-label="${esc(f.path)}">${'\n' + esc(draft ?? f.content)}</textarea>`}
      ${sub.saveError ? `<p class="error">${esc(sub.saveError)}</p>${sub.output ? `<pre class="ftl-out">${esc(sub.output)}</pre>` : ''}` : sub.saved ? `<p class="dim ftl-small">${esc(sub.saved)}</p>` : ''}
      <div class="ftl-actions"><button class="accent" data-act="file-save" ${f.error || sub.saving ? 'disabled' : ''}>${esc(this.t('dk.fSave'))}</button>${this.doBtn(this.t('dk.fApply'), { action: 'project.start', name: sub.name }, 'dk.cApply', { name: sub.name })}<button data-act="file-close" class="ftl-mini">${esc(this.t('dk.fClose'))}</button></div>
      <p class="dim ftl-small">${esc(this.t('dk.fHint'))}${h.status?.probe?.dsm ? ' ' + esc(this.t('dk.fDsm')) : ''}</p>
    </div>`
  }

  wireFiles(h) {
    const sub = this.sub
    const file = () => sub.data[sub.i] || sub.data[0]
    const editor = this.querySelector('[data-editor]')
    editor?.addEventListener('input', () => {
      const f = file()
      if (editor.value === f.content) this.drafts.delete(h.id + f.path)
      else this.drafts.set(h.id + f.path, editor.value)
    })
    this.querySelectorAll('[data-file]').forEach((b) =>
      b.addEventListener('click', () => {
        Object.assign(sub, { i: Number(b.dataset.file), saved: '', saveError: '', output: '' })
        this.render()
      }),
    )
    this.querySelector('[data-act="file-close"]')?.addEventListener('click', async () => {
      const open = (sub.data || []).filter((f) => this.drafts.has(h.id + f.path))
      if (open.length && !(await this.ferrumnix.confirm(this.t('dk.cDiscard'), { details: open.map((f) => f.path).join(', ') }))) return
      open.forEach((f) => this.drafts.delete(h.id + f.path))
      this.sub = null
      this.render()
    })
    this.querySelector('[data-act="file-save"]')?.addEventListener('click', async () => {
      const f = file()
      const content = this.drafts.get(h.id + f.path) ?? f.content
      Object.assign(sub, { saving: true, saved: '', saveError: '', output: '' })
      this.render()
      try {
        const res = await this.ferrumnix.api('PUT', `/hosts/${encodeURIComponent(h.id)}/projects/${encodeURIComponent(sub.name)}/files`, { path: f.path, content, etag: f.etag })
        if (res.error) {
          sub.saveError = this.tr.err[res.error] || res.error
          sub.output = res.output || ''
        } else {
          Object.assign(f, res.file)
          this.drafts.delete(h.id + f.path)
          sub.saved = res.copy ? this.t('dk.fCopy', { name: res.copy.split('/').pop() }) : this.t('dk.fSaved')
        }
      } catch (err) {
        sub.saveError = this.errText(err)
      }
      sub.saving = false
      if (this.sub === sub) this.render()
    })
  }

  // followLog hält ein offenes Log aktuell, solange "Live" an ist. Nur der Text wird getauscht, und
  // gerollt wird nur, wenn das Ende zu sehen war.
  followLog(h) {
    clearTimeout(this.logTimer)
    const sub = this.sub
    if (sub?.kind !== 'logs' || !sub.live) return
    this.logTimer = setTimeout(async () => {
      if (this.sub !== sub || !this.isConnected) return
      if (!document.hidden) {
        try {
          sub.data = (await this.ferrumnix.get(`/hosts/${encodeURIComponent(h.id)}/containers/${encodeURIComponent(sub.name)}/logs`)).log || ' '
          sub.error = ''
        } catch (err) {
          sub.error = this.errText(err)
        }
        const el = this.sub === sub && this.querySelector('.ftl-log')
        if (el) {
          const end = el.scrollHeight - el.scrollTop - el.clientHeight < 40
          el.textContent = sub.error || sub.data
          if (end) el.scrollTop = el.scrollHeight
        }
      }
      this.followLog(h)
    }, 3000)
  }

  dockerHTML(d, h, view) {
    const img = h.status?.images
    const fresh = new Set((img?.items || []).filter((x) => x.state === 'new').flatMap((x) => x.containers))
    const auth = (img?.items || []).filter((x) => x.error === 'registry_auth').length
    const badge = (names) => (names.some((n) => fresh.has(n)) ? `<span class="ftl-badge warn">${esc(this.t('dk.newImage'))}</span>` : '')
    const busy = this.sub?.kind === 'logs' ? this.sub : null
    const own = new Set(h.status?.probe?.ownProjects || [])
    const trouble = Object.fromEntries((h.trouble || []).map((x) => [x.name, x.bad]))
    const st = (x) => (this.stats?.host === h.id && this.stats.data[x.name]) || { cpu: -1, mem: -1 }
    const list = this.dockSort === 'name' ? d.containers : d.containers.slice().sort((a, b) => st(b)[this.dockSort] - st(a)[this.dockSort])
    const is = (kind, name) => this.sub?.kind === kind && this.sub.name === name
    const rows = list.map((x) => {
      const up = x.state === 'running'
      const bad = trouble[x.name]
      const cls = bad || x.health === 'unhealthy' || x.state === 'dead' || x.state === 'restarting' ? 'error' : up ? 'ok' : ''
      const btns = [
        up ? this.doBtn(this.t('dk.restart'), { action: 'container.restart', name: x.name }) + this.doBtn(this.t('dk.stop'), { action: 'container.stop', name: x.name }, 'dk.cStop', { name: x.name })
          : this.doBtn(this.t('dk.start'), { action: 'container.start', name: x.name }) + this.doBtn(this.t('dk.remove'), { action: 'container.remove', name: x.name }, 'dk.cRemove', { name: x.name }),
        `<button class="ftl-mini ${is('info', x.name) ? 'ftl-on' : ''}" data-info="${esc(x.name)}">${esc(this.t('dk.info'))}</button>`,
        `<button class="ftl-mini ${is('logs', x.name) ? 'ftl-on' : ''}" data-logs="${esc(x.name)}">${esc(this.t('dk.logs'))}</button>`,
        up ? `<button class="ftl-mini" data-term-in="docker/${esc(encodeURIComponent(x.name))}">${esc(this.t('tm.button'))}</button>` : '',
      ].join('')
      return `<div class="ftl-item"><div class="ftl-item-main">${this.state(cls, x.name)}${bad ? `<span class="ftl-badge err">${esc(this.t('dk.bad.' + bad))}</span>` : ''}${badge([x.name])}${up ? `<span class="ftl-small ftl-stat" data-stat="${esc(x.name)}">${esc(this.statText(x.name))}</span>` : ''}<span class="dim ftl-mono">${esc(x.image)}</span><span class="dim ftl-small">${esc(x.status)}${x.project ? ' · ' + esc(x.project) : ''}${x.ports ? ' · ' + esc(x.ports) : ''}</span></div><div class="ftl-btns">${btns}</div></div>
        ${is('info', x.name) ? this.containerHTML(this.sub) : ''}
        ${busy?.name === x.name ? `<div class="ftl-actions"><button class="ftl-mini ${busy.live ? 'ftl-on' : ''}" data-act="live" aria-pressed="${!!busy.live}">${esc(this.t(busy.live ? 'dk.liveOn' : 'dk.live'))}</button></div><pre class="ftl-out ftl-log">${esc(busy.error || (busy.data ?? this.t('loading')))}</pre>` : ''}`
    })
    const projects = d.projects.map((x) => {
      const v = { name: x.name }
      const mine = own.has(x.name)
      const on = /running/.test(x.status)
      return `<div class="ftl-item"><div class="ftl-item-main">${this.state(on ? 'ok' : '', x.name)}${mine ? `<span class="ftl-badge">${esc(this.t('dk.own'))}</span>` : ''}${h.projects?.[x.name]?.auto ? `<span class="ftl-badge">${esc(this.t('dk.auto'))}</span>` : ''}${badge(d.containers.filter((c) => c.project === x.name).map((c) => c.name))}<span class="dim ftl-small">${esc(x.status || this.t('dk.notStarted'))}</span><span class="dim ftl-mono">${esc(x.files)}</span></div>
        <div class="ftl-btns">${this.doBtn(this.t('dk.update'), { action: 'project.update', ...v }, 'dk.cUpdate', v)}${on ? '' : this.doBtn(this.t('dk.start'), { action: 'project.start', ...v })}${x.status ? this.doBtn(this.t('dk.restart'), { action: 'project.restart', ...v }) : ''}${mine || !x.status ? '' : this.doBtn(this.t('dk.stop'), { action: 'project.stop', ...v }, 'dk.cPStop', v)}<button class="ftl-mini ${is('files', x.name) ? 'ftl-on' : ''}" data-files="${esc(x.name)}">${esc(this.t('dk.files'))}</button>${mine ? '' : `<button class="ftl-mini" data-drop="${esc(x.name)}" ${this.run?.running ? 'disabled' : ''}>${esc(this.t('dk.removeProject'))}</button>`}</div></div>${is('files', x.name) ? this.filesHTML(this.sub, h) : ''}`
    })
    if (view === 'volumes') return this.volumesHTML(this.sub?.kind === 'volumes' ? this.sub : {})
    if (view === 'auto') return this.autoHTML(d, h)
    if (view === 'images') {
      const word = { new: 'dk.newImage', current: 'dk.imgCurrent', local: 'dk.imgLocal', unknown: 'dk.imgUnknown' }
      const items = (img?.items || []).slice().sort((a, b) => (b.state === 'new') - (a.state === 'new'))
      return `<div class="ftl-actions"><button class="ftl-mini" data-act="images" ${this.imagesBusy ? 'disabled' : ''}>${esc(this.t('dk.imgCheck'))}</button>${this.doBtn(this.t('dk.prune'), { action: 'images.prune' }, 'dk.cPrune')}</div>
        <p class="dim ftl-small ftl-note">${esc(img ? this.t('dk.imgChecked', { when: this.when(img.checked) }) : this.t('dk.imgNever'))} · ${esc(this.t('dk.images', { n: d.images, r: d.reclaim || '0B' }))}${auth ? ' · ' + esc(this.t('dk.imgAuth', { n: auth })) : ''}</p>
        ${items.length ? this.table(null, items.map((x) => [`<span class="ftl-mono">${esc(x.ref)}</span>`, `<span class="ftl-badge ${x.state === 'new' ? 'warn' : ''}">${esc(this.t(word[x.state] || word.unknown))}</span>`, `<span class="dim">${esc((x.containers || []).join(', '))}</span>`])) : ''}`
    }
    if (view === 'containers') {
      const sorts = { name: 'dk.byName', cpu: 'dk.byCpu', mem: 'dk.byMem' }
      return `<div class="ftl-actions">${Object.entries(sorts).map(([k, l]) => `<button class="ftl-mini ${this.dockSort === k ? 'ftl-on' : ''}" data-dsort="${k}" aria-pressed="${this.dockSort === k}">${esc(this.t(l))}</button>`).join('')}<span class="ftl-grow"></span><span class="dim ftl-small">Docker ${esc(d.version)}</span></div>
        ${rows.join('') || `<p class="dim">${esc(this.t('dk.none'))}</p>`}`
    }
    return `<div class="ftl-actions"><button class="ftl-mini ${this.sub?.kind === 'new' ? 'ftl-on' : ''}" data-newproject>${esc(this.t('dk.newProject'))}</button></div>
      ${this.sub?.kind === 'new' ? this.newProjectHTML(h) : ''}
      ${projects.join('') || `<p class="dim">${esc(this.t('dk.noProjects'))}</p>`}`
  }

  subState(sub) {
    if (sub.error) return `<div class="ftl-sub"><p class="error">${esc(sub.error)}</p></div>`
    return sub.data ? '' : `<div class="ftl-sub"><p class="dim">${esc(this.t('loading'))}</p></div>`
  }

  containerHTML(sub) {
    const wait = this.subState(sub)
    if (wait) return wait
    const c = sub.data
    const facts = [
      [this.t('dk.image'), `<span class="ftl-mono">${esc(c.image)} (${esc(c.imageId)})</span>`],
      c.created && [this.t('dk.created'), esc(this.when(c.created))],
      c.started && [this.t('dk.started'), esc(this.when(c.started))],
      c.finished && (c.exitCode || c.finished > (c.started || '')) && [this.t('dk.ended'), esc(`${this.when(c.finished)} · ${this.t('dk.exit')} ${c.exitCode}`) + (c.oomKilled ? ` <span class="ftl-err">${esc(this.t('dk.oom'))}</span>` : '')],
      c.error && ['', `<span class="ftl-err">${esc(c.error)}</span>`],
      [this.t('dk.policy'), esc(c.policy && c.policy !== 'no' ? c.policy : this.t('dk.noPolicy')) + (c.restarts ? ` · ${esc(this.t('dk.restarts'))}: ${c.restarts}` : '')],
      c.health && [this.t('dk.health'), `<span>${esc(c.health)}${c.healthLog ? ` <span class="dim ftl-mono">${esc(c.healthLog)}</span>` : ''}</span>`],
      c.memLimit && [this.t('dk.memLimit'), esc(bytes(c.memLimit))],
      (c.user || c.privileged) && [this.t('dk.user'), esc(c.user || 'root') + (c.privileged ? ` <span class="ftl-badge warn">${esc(this.t('dk.privileged'))}</span>` : '')],
      c.networks.length && [this.t('dk.networks'), esc(c.networks.map((n) => n.name + (n.ip ? ` (${n.ip})` : '')).join(', '))],
    ].filter(Boolean)
    return `<div class="ftl-sub"><dl class="ftl-facts">${facts.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${v}</dd>`).join('')}</dl>
      ${c.mounts.length ? this.h3(this.t('dk.mounts')) + this.table(null, c.mounts.map((m) => [`<span class="ftl-mono">${esc(m.target)}</span>`, `<span class="ftl-mono">${esc(m.name || m.source)}</span>${m.rw ? '' : ` <span class="ftl-badge">${esc(this.t('dk.readOnly'))}</span>`}`])) : ''}</div>`
  }

  volumesHTML(sub) {
    const wait = this.subState(sub)
    if (wait) return wait
    return `<div><p class="dim ftl-small ftl-note">${esc(this.t('dk.vHint'))}</p>
      ${sub.data.map((v) => `<div class="ftl-item"><div class="ftl-item-main"><span class="ftl-mono">${esc(v.name)}</span>${v.size >= 0 ? `<span class="ftl-small">${esc(bytes(v.size))}</span>` : ''}${v.usedBy.length ? `<span class="dim ftl-small">${esc(this.t('dk.vUsed', { names: v.usedBy.join(', ') }))}</span>` : `<span class="ftl-badge warn">${esc(this.t('dk.vUnused'))}</span>`}</div>${v.usedBy.length ? '' : `<div class="ftl-btns">${this.doBtn(this.t('dk.remove'), { action: 'volume.remove', name: v.name }, 'dk.cVolume', { name: v.name })}</div>`}</div>`).join('') || `<p class="dim">${esc(this.t('dk.vNone'))}</p>`}</div>`
  }

  // projectBase schlägt vor, wo neue Projekte liegen: dort, wo die meisten vorhandenen sind.
  projectBase(d, h) {
    const count = {}
    for (const p of d.projects) {
      const dir = p.files.split(',')[0].split('/').slice(0, -2).join('/')
      if (dir) count[dir] = (count[dir] || 0) + 1
    }
    return Object.entries(count).sort((a, b) => b[1] - a[1])[0]?.[0] || (h.status?.probe?.dsm ? '/volume1/docker' : '/opt')
  }

  newProjectHTML(h) {
    const v = this.sub.draft
    const off = this.run?.running ? 'disabled' : ''
    return `<form class="ftl-sub ftl-form ftl-guest" data-project-form>
      <p class="dim ftl-small">${esc(this.t('dk.nHint'))}${h.status?.probe?.dsm ? ' ' + esc(this.t('dk.nDsm')) : ''}</p>
      <div class="ftl-cols"><label>${esc(this.t('dk.nName'))}<input name="name" required maxlength="60" pattern="[a-z0-9][a-z0-9_\\-]*" value="${esc(v.name)}" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
      <label class="ftl-wide">${esc(this.t('dk.nDir'))}<input name="dir" required maxlength="300" pattern="/[^,]+/[^,]+" value="${esc(v.dir)}" autocomplete="off" autocapitalize="off" spellcheck="false"></label></div>
      <label>${esc(this.t('dk.nFile'))}<textarea class="ftl-editor" name="content" spellcheck="false" autocapitalize="off" autocomplete="off" wrap="off" rows="14">${'\n' + esc(v.content)}</textarea></label>
      <label>${esc(this.t('dk.nEnv'))}<textarea class="ftl-editor" name="env" spellcheck="false" autocapitalize="off" autocomplete="off" wrap="off" rows="4" placeholder="NAME=...">${'\n' + esc(v.env)}</textarea></label>
      <div class="ftl-actions"><button type="submit" class="accent" ${off}>${esc(this.t('dk.nCreate'))}</button><button type="button" data-act="adopt" ${off}>${esc(this.t('dk.nAdopt'))}</button><button type="button" class="ftl-mini" data-act="sub-close">${esc(this.t('cancel'))}</button></div>
      <p class="dim ftl-small">${esc(this.t('dk.nAdoptHint'))}</p>
    </form>`
  }

  // dayBoxes: Wochentage zum Ankreuzen. 2024-01-07 war ein Sonntag; die Woche beginnt in der Anzeige mit Montag.
  dayBoxes(days) {
    const day = (d) => new Date(Date.UTC(2024, 0, 7 + d)).toLocaleDateString(this.ferrumnix?.lang || undefined, { weekday: 'long', timeZone: 'UTC' })
    return `<div class="ftl-actions ftl-days">${[1, 2, 3, 4, 5, 6, 0].map((d) => `<label class="ftl-check"><input type="checkbox" name="day" value="${d}" ${(days || []).includes(d) ? 'checked' : ''}> ${esc(day(d))}</label>`).join('')}</div>`
  }

  autoHTML(d, h) {
    const w = h.docker || {}
    const own = new Set(h.status?.probe?.ownProjects || [])
    if (!d.projects.length) return `<p class="dim">${esc(this.t('dk.aNone'))}</p>`
    return `<form class="ftl-form ftl-tile" data-auto>
      <p class="dim ftl-small">${esc(this.t('dk.aHint'))}${h.status?.projectsTried ? ' ' + esc(this.t('dk.aLast', { when: this.when(h.status.projectsTried) })) + '.' : ''}</p>
      <div class="ftl-fields ftl-flush">${d.projects.map((p) => `<label class="ftl-check"><input type="checkbox" name="p" value="${esc(p.name)}" ${h.projects?.[p.name]?.auto ? 'checked' : ''}> ${esc(p.name)}${own.has(p.name) ? ` <span class="ftl-badge">${esc(this.t('dk.own'))}</span>` : ''}</label>`).join('')}</div>
      ${own.size ? `<p class="dim ftl-small">${esc(this.t('dk.own'))}: ${esc(this.t('dk.aOwn'))}</p>` : ''}
      <div class="ftl-actions"><label class="ftl-check">${esc(this.t('pl.from'))} <input type="time" name="from" required value="${esc(w.from || '04:00')}"></label><label class="ftl-check">${esc(this.t('pl.to'))} <input type="time" name="to" required value="${esc(w.to || '06:00')}"></label></div>
      <div><span class="dim ftl-small">${esc(this.t('pl.days'))}</span>${this.dayBoxes(w.days)}</div>
      <div class="ftl-actions"><button type="submit" class="accent">${esc(this.t('save'))}</button><span class="dim ftl-small" data-saved></span></div>
    </form>`
  }

  wireDocker(h) {
    const id = encodeURIComponent(h.id)
    const each = (sel, fn) => this.querySelectorAll(sel).forEach((b) => b.addEventListener('click', () => fn(b)))
    const close = () => {
      this.sub = null
      this.render()
    }
    each('[data-act="sub-close"]', close)
    each('[data-dsort]', (b) => {
      this.dockSort = b.dataset.dsort
      this.statDrawn = !!this.stats
      this.render()
    })
    each('[data-info]', (b) => {
      const name = b.dataset.info
      if (this.sub?.kind === 'info' && this.sub.name === name) return close()
      this.openSub({ kind: 'info', name }, () => this.ferrumnix.get(`/hosts/${id}/containers/${encodeURIComponent(name)}/info`))
    })
    each('[data-newproject]', () => {
      if (this.sub?.kind === 'new') return close()
      const base = this.projectBase(this.current().data, h)
      this.sub = { kind: 'new', draft: { name: '', dir: base + '/', base, content: 'services:\n  app:\n    image: \n    restart: unless-stopped\n', env: '' } }
      this.render()
    })
    each('[data-drop]', async (b) => {
      const name = b.dataset.drop
      const pick = await this.ferrumnix.choose(this.t('dk.removeTitle', { name }), this.t('dk.removeAsk'), [this.t('dk.keepVolumes'), this.t('dk.dropVolumes')])
      if (pick === 0) this.action(h, { action: 'project.remove', name })
      else if (pick === 1 && (await this.ferrumnix.confirm(this.t('dk.cWipe', { name }), { danger: true }))) this.action(h, { action: 'project.wipe', name })
    })
    const form = this.querySelector('[data-project-form]')
    if (form) {
      const sub = this.sub
      form.addEventListener('input', (e) => {
        const v = sub.draft
        // Der Ordner folgt dem Namen, bis ihn jemand selbst ändert.
        if (e.target.name === 'name' && v.dir === v.base + '/' + v.name) {
          v.dir = v.base + '/' + e.target.value
          form.elements.dir.value = v.dir
        }
        v[e.target.name] = e.target.value
      })
      const send = (project) => {
        if (!form.elements.name.reportValidity() || !form.elements.dir.reportValidity()) return
        sub.sent = true
        this.action(h, { action: 'project.create', name: sub.draft.name, project: { dir: sub.draft.dir.replace(/\/+$/, ''), ...project } })
      }
      form.addEventListener('submit', (e) => {
        e.preventDefault()
        send({ content: sub.draft.content, env: sub.draft.env })
      })
      this.querySelector('[data-act="adopt"]').addEventListener('click', () => send({ adopt: true }))
    }
    this.querySelector('[data-auto]')?.addEventListener('submit', async (e) => {
      e.preventDefault()
      const d = new FormData(e.target)
      const saved = e.target.querySelector('[data-saved]')
      try {
        Object.assign(h, { projects: {}, docker: {} }, await this.ferrumnix.api('PUT', `/hosts/${id}/docker`, { auto: d.getAll('p'), from: d.get('from'), to: d.get('to'), days: d.getAll('day').map(Number) }))
        saved.textContent = this.t('pl.saved')
      } catch (err) {
        saved.textContent = this.errText(err)
      }
    })
  }

  proxmoxHTML(d, h, view) {
    const guests = d.guests.map((g) => {
      const v = { name: g.name || String(g.id) }
      const r = { type: g.type, id: g.id }
      const up = g.status === 'running'
      const open = this.sub?.kind === 'snapshots' && this.sub.guest === g.id ? this.sub : null
      const form = ['set', 'clone'].includes(this.sub?.kind) && this.sub.guest === g.id ? this.sub : null
      const formBtn = (kind) => `<button class="ftl-mini ${form?.kind === kind ? 'ftl-on' : ''}" data-guest-${kind}="${g.id}" ${this.run?.running ? 'disabled' : ''}>${esc(this.t('px.' + kind))}</button>`
      const btns = (g.template ? [] : [
        up ? this.doBtn(this.t('px.shutdown'), { action: 'guest.shutdown', ...r }, 'px.cShutdown', v) + this.doBtn(this.t('px.reboot'), { action: 'guest.reboot', ...r }, 'px.cReboot', v) + this.doBtn(this.t('px.stop'), { action: 'guest.stop', ...r }, 'px.cStop', v)
          : this.doBtn(this.t('px.start'), { action: 'guest.start', ...r }),
        `<button class="ftl-mini ${open ? 'ftl-on' : ''}" data-snaps="${g.id}">${esc(this.t('px.snapshots'))}</button>`,
        `<button class="ftl-mini" data-backup="${g.id}" ${this.run?.running ? 'disabled' : ''}>${esc(this.t('px.backup'))}</button>`,
      ]).concat(g.type === 'lxc' && up ? `<button class="ftl-mini" data-term-in="lxc/${g.id}">${esc(this.t('tm.button'))}</button>` : '', formBtn('set'), formBtn('clone')).join('')
      const usage = up ? `CPU ${(g.cpu * 100).toFixed(0)} % / ${g.cpus} · ${esc(this.t('memory'))} ${bytes(g.mem)} / ${bytes(g.maxMem)} · ${esc(this.t('uptime'))} ${esc(this.uptime(g.uptime))}` : `${g.cpus} CPU · ${bytes(g.maxMem)}`
      const snaps = !open ? '' : `<div class="ftl-sub">${open.error ? `<p class="error">${esc(open.error)}</p>` : !open.data ? `<p class="dim">${esc(this.t('loading'))}</p>`
        : `${open.data.length ? open.data.map((x) => `<div class="ftl-item"><div class="ftl-item-main"><strong>${esc(x.name)}</strong><span class="dim ftl-small">${esc(this.when(x.at))}${x.description ? ' · ' + esc(x.description) : ''}</span></div><div class="ftl-btns">${this.doBtn(this.t('px.rollback'), { action: 'guest.rollback', ...r, name: x.name }, 'px.cRollback', { ...v, snap: x.name })}${this.doBtn(this.t('px.del'), { action: 'guest.delsnapshot', ...r, name: x.name }, 'px.cDel', { ...v, snap: x.name })}</div></div>`).join('') : `<p class="dim">${esc(this.t('px.noSnaps'))}</p>`}
          <div><button class="ftl-mini" data-newsnap="${g.id}" ${this.run?.running ? 'disabled' : ''}>${esc(this.t('px.newSnap'))}</button></div>`}</div>`
      return `<div class="ftl-item"><div class="ftl-item-main">${this.state(up ? 'ok' : '', `${g.id} ${g.name}`)}<span class="ftl-badge">${g.type === 'lxc' ? 'LXC' : 'VM'}</span>${g.template ? `<span class="ftl-badge">${esc(this.t('px.template'))}</span>` : ''}${g.lock ? `<span class="ftl-badge warn">${esc(g.lock)}</span>` : ''}<span class="dim ftl-small">${usage}</span></div><div class="ftl-btns">${btns}</div></div>${snaps}${form ? this.guestForm(form, g, d) : ''}`
    })
    if (view === 'storage') return d.storage.map((x) => `<div class="ftl-row"><span class="ftl-dot ${x.active ? 'ok' : 'error'}"></span><span class="ftl-lbl">${esc(x.name)}</span>${x.total ? this.bar(x.used, x.total) : ''}<span class="dim">${esc(x.type)}${x.total ? ', ' + esc(this.t('freeOf', { free: bytes(x.total - x.used), total: bytes(x.total) })) : ''}</span></div>`).join('')
    if (view === 'backups') return this.table(null, d.backups.map((x) => [esc(this.when(x.start)), esc(x.id || ''), x.end ? this.state(x.status === 'OK' ? 'ok' : 'error', x.status) : esc(this.t('running'))]))
    return guests.join('') || `<p class="dim">${esc(this.t('px.none'))}</p>`
  }

  // guestForm ist das Formular zum Ändern oder Klonen eines Gasts. Eingaben stehen in sub.draft und
  // überstehen so das Neuzeichnen.
  guestForm(sub, g, d) {
    if (sub.error) return `<div class="ftl-sub"><p class="error">${esc(sub.error)}</p></div>`
    if (!sub.data) return `<div class="ftl-sub"><p class="dim">${esc(this.t('loading'))}</p></div>`
    const c = sub.data
    const v = sub.draft
    const lxc = g.type === 'lxc'
    const up = g.status === 'running'
    const num = (name, label, min, max, more = '') => `<label>${esc(label)}<input type="number" name="${name}" min="${min}" ${max ? `max="${max}"` : ''} value="${esc(v[name])}" ${more}></label>`
    const name = `<label class="ftl-wide">${esc(this.t('px.name'))}<input name="name" ${sub.kind === 'clone' || c.name ? 'required' : ''} maxlength="253" pattern="[A-Za-z0-9]([A-Za-z0-9\\-]*[A-Za-z0-9])?(\\.[A-Za-z0-9]([A-Za-z0-9\\-]*[A-Za-z0-9])?)*" value="${esc(v.name)}" autocomplete="off" autocapitalize="off" spellcheck="false"></label>`
    const hint = (text) => `<p class="dim ftl-small">${esc(text)}</p>`
    const end = (label) => `<div class="ftl-actions"><button type="submit" class="accent" ${this.run?.running ? 'disabled' : ''}>${esc(label)}</button><button type="button" class="ftl-mini" data-act="guest-close">${esc(this.t('cancel'))}</button></div>`
    if (sub.kind === 'clone') {
      const stores = d.storage.filter((x) => x.active && (lxc ? x.rootdir : x.images))
      return `<form class="ftl-sub ftl-form ftl-guest" data-guest-form>
        <div class="ftl-cols">${name}${num('id', this.t('px.cloneId'), 100, 999999999, 'required')}</div>
        ${g.template ? `<label class="ftl-check"><input type="checkbox" name="linked" ${v.linked ? 'checked' : ''}> ${esc(this.t('px.linked'))}</label>` : ''}
        <label>${esc(this.t('px.cloneStore'))}<select name="storage" ${v.linked ? 'disabled' : ''}><option value="">${esc(this.t('px.sameStore'))}</option>${stores.map((x) => `<option value="${esc(x.name)}" ${v.storage === x.name ? 'selected' : ''}>${esc(`${x.name} (${this.t('freeOf', { free: bytes(x.total - x.used), total: bytes(x.total) })})`)}</option>`).join('')}</select></label>
        ${up ? hint(this.t(lxc ? 'px.cloneRunCT' : 'px.cloneRunVM')) : ''}${hint(this.t('px.cloneHint'))}
        ${end(this.t('px.doClone'))}</form>`
    }
    const cores = c.maxCores ? Math.max(c.cores, Math.floor(c.maxCores / Math.max(1, c.sockets))) : 0
    return `<form class="ftl-sub ftl-form ftl-guest" data-guest-form>
      ${c.pending.length ? `<p><span class="ftl-badge warn">${esc(this.t('px.pending', { list: c.pending.map((k) => ({ cores: this.t('px.cores'), memory: this.t('memory'), name: this.t('px.name'), hostname: this.t('px.name') })[k] || k).join(', ') }))}</span></p>` : ''}
      <div class="ftl-cols">${name}</div>
      <div class="ftl-cols">${num('cores', c.sockets > 1 ? this.t('px.perSocket', { n: c.sockets }) : this.t('px.cores'), 1, cores, lxc ? `placeholder="${esc(this.t('px.coresAll'))}"` : 'required')}${num('memory', this.t('px.memMB'), 16, c.maxMemory ? Math.max(c.memory, c.maxMemory) : 0, 'required')}${lxc ? num('swap', this.t('px.swapMB'), 0, 0, 'required') : ''}</div>
      <label class="ftl-check"><input type="checkbox" name="onboot" ${v.onboot ? 'checked' : ''}> ${esc(this.t('px.onboot'))}</label>
      <div class="ftl-cols">${num('order', this.t('px.order'), 0, 9999, `placeholder="${esc(this.t('px.orderNone'))}"`)}</div>
      ${c.maxCores ? hint(this.t('px.nodeHas', { c: c.maxCores, m: bytes(c.maxMemory * 1048576) }) + (c.balloon && c.balloon < c.memory ? ' ' + this.t('px.balloon', { m: bytes(c.balloon * 1048576) }) : '')) : ''}
      ${up ? hint(this.t(lxc ? 'px.lxcNow' : 'px.vmLater')) : ''}
      ${end(this.t('save'))}</form>`
  }

  // openGuest öffnet das Formular; derselbe Knopf schließt es wieder.
  openGuest(h, g, kind) {
    if (!g) return
    if (this.sub?.kind === kind && this.sub.guest === g.id) {
      this.sub = null
      return this.render()
    }
    const base = `/hosts/${encodeURIComponent(h.id)}`
    const sub = { kind, guest: g.id }
    this.openSub(sub, async () => {
      if (kind === 'clone') {
        const { id } = await this.ferrumnix.get(base + '/nextid')
        sub.draft = { name: (g.name || 'guest') + (g.template ? '' : '-2'), id: id || '', linked: !!g.template, storage: '' }
        return { id }
      }
      const c = await this.ferrumnix.get(`${base}/guests/${g.type}/${g.id}/config`)
      sub.draft = { name: c.name, cores: c.cores || '', memory: c.memory, swap: c.swap, onboot: c.onboot, order: c.order < 0 ? '' : c.order }
      return c
    })
  }

  wireGuest(h) {
    const form = this.querySelector('[data-guest-form]')
    const sub = this.sub
    const g = this.current()?.data?.guests?.find((x) => x.id === sub?.guest)
    if (!form || !g) return
    form.addEventListener('input', (e) => {
      sub.draft[e.target.name] = e.target.type === 'checkbox' ? e.target.checked : e.target.value
      if (e.target.name === 'linked') this.render()
    })
    this.querySelector('[data-act="guest-close"]').addEventListener('click', () => {
      this.sub = null
      this.render()
    })
    form.addEventListener('submit', async (e) => {
      e.preventDefault()
      const v = sub.draft
      const name = v.name.trim()
      const req = { action: 'guest.' + sub.kind, type: g.type, id: g.id }
      if (sub.kind === 'clone') req.clone = { id: Number(v.id), name, linked: !!v.linked, storage: v.linked ? '' : v.storage }
      else {
        const c = sub.data
        // Nur, was sich geändert hat: so bleibt auch ein Name stehen, den Proxmox heute anders schriebe.
        const next = { name, cores: Number(v.cores), memory: Number(v.memory), onboot: !!v.onboot, order: v.order === '' ? -1 : Number(v.order), ...(g.type === 'lxc' ? { swap: Number(v.swap) } : {}) }
        req.set = { digest: c.digest }
        for (const k of Object.keys(next)) if (next[k] !== c[k]) req.set[k] = next[k]
        if (Object.keys(req.set).length === 1) {
          this.sub = null
          return this.render()
        }
        if (g.type === 'lxc' && g.status === 'running' && req.set.memory < c.memory && !(await this.ferrumnix.confirm(this.t('px.cLower', { name: g.name || g.id })))) return
      }
      await this.action(h, req)
      if (!this.error && this.sub === sub) {
        this.sub = null
        this.render()
      }
    })
  }

  dsmHTML(d, h, view) {
    if (view === 'proxy') return this.proxyHTML(d)
    if (view === 'replicas') return this.replicasHTML(this.sub?.kind === 'replicas' ? this.sub : {})
    if (view === 'shares') return this.volumeBars(d, h) + (d.shares.map((x) => this.shareHTML(x)).join('') || `<p class="dim">${esc(this.t('noData'))}</p>`)
    return `${d.update ? `<p><span class="ftl-badge warn">${esc(this.t('ds.newDsm', { v: d.update }))}</span></p>` : ''}
      ${d.noRoot ? `<p class="dim ftl-small">${esc(this.t('ds.noRoot'))}</p>` : ''}
      ${d.packages.map((x) => `<div class="ftl-item"><div class="ftl-item-main">${this.state(x.running ? 'ok' : '', x.name)}<span class="dim ftl-mono">${esc(x.version)}</span>${x.update ? `<span class="ftl-badge warn">${esc(this.t('ds.update', { v: x.update }))}</span>` : ''}</div>
        <div class="ftl-btns">${x.running ? this.doBtn(this.t('ds.stop'), { action: 'package.stop', name: x.id }, 'ds.cStop', { name: x.name }) : this.doBtn(this.t('ds.start'), { action: 'package.start', name: x.id })}</div></div>`).join('')}`
  }

  // volumeBars zeigt, wie voll die Volumes sind, auf denen Freigaben liegen.
  volumeBars(d, h) {
    const vols = [...new Set(d.shares.map((x) => x.volume).filter(Boolean))].sort()
    return vols.map((v) => (h.status?.probe?.disks || []).find((x) => x.mount === v)).filter(Boolean)
      .map((x) => `<div class="ftl-row"><span class="ftl-lbl ftl-mono">${esc(x.mount)}</span>${this.bar(x.used, x.total)} <span class="dim">${esc(this.t('freeOf', { free: bytes(x.free), total: bytes(x.total) }))}</span></div>`).join('')
  }

  shareHTML(x) {
    const open = this.sub?.kind === 'sharesnaps' && this.sub.name === x.name ? this.sub : null
    const mb = (n) => bytes(n * 1048576)
    const size = x.quotaMB ? this.t('ds.quota', { used: x.usedMB ? mb(x.usedMB) : '?', quota: mb(x.quotaMB) }) : x.usedMB ? this.t('ds.used', { used: mb(x.usedMB) }) : ''
    return `<div class="ftl-item"><div class="ftl-item-main"><strong>${esc(x.name)}</strong><span class="dim ftl-mono">${esc(x.volume || '')}</span>${x.encrypted ? `<span class="ftl-badge">${esc(this.t('ds.encrypted'))}</span>` : ''}${x.recycleBin ? `<span class="ftl-badge">${esc(this.t('ds.recycle'))}</span>` : ''}${size ? `<span class="ftl-small">${esc(size)}</span>` : ''}${x.desc ? `<span class="dim ftl-small">${esc(x.desc)}</span>` : ''}</div>
      ${x.snapshots ? `<div class="ftl-btns"><button class="ftl-mini ${open ? 'ftl-on' : ''}" data-sharesnaps="${esc(x.name)}">${esc(this.t('ds.snapshots'))}</button></div>` : ''}</div>${open ? this.shareSnapsHTML(open) : ''}`
  }

  // snapWhen macht aus der Kennung (GMT+01-2026.12.12-14.03.05) eine Zeit.
  snapWhen(s) {
    const m = /^GMT([+-]\d\d):?(\d\d)?-(\d{4})\.(\d\d)\.(\d\d)-(\d\d)\.(\d\d)\.(\d\d)$/.exec(s)
    return m ? this.when(`${m[3]}-${m[4]}-${m[5]}T${m[6]}:${m[7]}:${m[8]}${m[1]}:${m[2] || '00'}`) : s
  }

  shareSnapsHTML(sub) {
    if (sub.browse) return this.browseHTML(sub)
    const wait = this.subState(sub)
    if (wait) return wait
    const free = (x) => !x.locked && !x.replica
    return `<div class="ftl-sub">${sub.data.map((x) => `<div class="ftl-item"><div class="ftl-item-main"><input type="checkbox" class="ftl-box" data-delsnap="${esc(x.time)}" aria-label="${esc(this.snapWhen(x.time))}" ${sub.del?.has(x.time) ? 'checked' : ''} ${free(x) ? '' : 'disabled'}><strong>${esc(this.snapWhen(x.time))}</strong>${x.own ? `<span class="ftl-badge">${esc(this.t('ds.snapOwn'))}</span>` : ''}${x.auto ? `<span class="ftl-badge">${esc(this.t('ds.snapAuto'))}</span>` : ''}${x.locked ? `<span class="ftl-badge">${esc(this.t('ds.snapLocked'))}</span>` : ''}${x.replica ? `<span class="ftl-badge">${esc(this.t('ds.snapReplica'))}</span>` : ''}<span class="dim ftl-small">${esc((x.desc || '').replace(/^FerrumTix(: )?/, ''))}</span></div>
      <div class="ftl-btns"><button class="ftl-mini" data-browse="${esc(x.time)}">${esc(this.t('ds.browse'))}</button>${free(x) ? this.doBtn(this.t('ds.del'), { action: 'share.delsnapshot', name: sub.name, paths: [x.time] }, 'ds.cDelSnap', { when: this.snapWhen(x.time) }) : ''}</div></div>`).join('') || `<p class="dim">${esc(this.t('ds.noSnaps'))}</p>`}
      <div class="ftl-actions"><button class="ftl-mini" data-snapshare="${esc(sub.name)}" ${this.run?.running ? 'disabled' : ''}>${esc(this.t('ds.newSnap'))}</button><button class="ftl-mini" data-delsnaps hidden>${esc(this.t('ds.delSel'))}</button><span class="dim ftl-small" data-delcount></span></div>
      <p class="dim ftl-small">${esc(this.t('ds.snapHint'))}</p></div>`
  }

  wireDelSnaps(h) {
    const sub = this.sub
    const button = this.querySelector('[data-delsnaps]')
    if (!button || sub?.kind !== 'sharesnaps') return
    sub.del ||= new Set()
    const show = () => {
      button.hidden = !sub.del.size
      button.disabled = !!this.run?.running
      this.querySelector('[data-delcount]').textContent = sub.del.size ? this.t('ds.picked', { n: sub.del.size }) : ''
    }
    this.querySelectorAll('[data-delsnap]').forEach((x) =>
      x.addEventListener('change', () => {
        if (x.checked) sub.del.add(x.dataset.delsnap)
        else sub.del.delete(x.dataset.delsnap)
        show()
      }),
    )
    button.addEventListener('click', async () => {
      const paths = [...sub.del]
      const ask = paths.length === 1 ? this.t('ds.cDelSnap', { when: this.snapWhen(paths[0]) }) : this.t('ds.cDelSnaps', { n: paths.length, name: sub.name })
      if (await this.ferrumnix.confirm(ask, { danger: true, details: paths.slice(0, 20).map((x) => this.snapWhen(x)).join(', ') + (paths.length > 20 ? ' ...' : '') })) this.action(h, { action: 'share.delsnapshot', name: sub.name, paths })
    })
    show()
  }

  peerName(p) {
    return p.local ? this.t('ds.replLocal') : p.peer || '?'
  }

  replicasHTML(sub) {
    if (sub.error) return `<p class="error">${esc(sub.error)}</p>`
    if (!sub.data) return `<p class="dim">${esc(this.t('loading'))}</p>`
    const when = (s) => this.when(s * 1000)
    return `${sub.data.map((p) => {
      const starting = !p.running && this.synced?.id === p.id && Date.now() - this.synced.at < 60000 && !((p.last?.begin || 0) * 1000 > this.synced.at - 60000)
      const busy = p.running ? this.t('ds.replBusy') + (p.percent >= 0 ? ` ${p.percent} %` : '') + (p.running.size ? `, ${bytes(p.running.size)}` : '') : starting ? this.t('ds.replStart') : ''
      const last = p.last ? this.t(p.last.ok ? 'ds.replLast' : 'ds.replFailed', { when: when(p.last.finish || p.last.begin), size: bytes(p.last.size || 0) }) : this.t('ds.replNever')
      return `<div class="ftl-item"><div class="ftl-item-main">${this.state(busy || p.last?.ok ? 'ok' : p.last ? 'error' : '', p.name)}${p.lun ? `<span class="ftl-badge">${esc(this.t('ds.replLun'))}</span>` : ''}<span class="dim">${esc(this.t(p.sends ? 'ds.replTo' : 'ds.replFrom', { peer: this.peerName(p) }))}</span>${busy ? `<span class="ftl-badge">${esc(busy)}</span>` : ''}<span class="${p.last && !p.last.ok ? 'error' : 'dim'} ftl-small">${esc(last)}</span>${p.sends && p.next ? `<span class="dim ftl-small">${esc(this.t('ds.replNext', { when: when(p.next) }))}</span>` : ''}</div>
        ${p.sends ? `<div class="ftl-btns"><button class="ftl-mini" data-sync="${esc(p.id)}" ${!p.canSync || busy || this.run?.running ? 'disabled' : ''}>${esc(this.t('ds.sync'))}</button></div>` : ''}</div>`
    }).join('') || `<p class="dim">${esc(this.t('ds.noPlans'))}</p>`}
      <p class="dim ftl-small">${esc(this.t('ds.replHint'))}</p>`
  }

  // openReplicas holt die Pläne; solange etwas überträgt, alle 5 Sekunden neu.
  async openReplicas(id) {
    clearTimeout(this.replTimer)
    const old = this.sub?.kind === 'replicas' && this.sub.host === id ? this.sub : null
    const sub = { kind: 'replicas', host: id, data: old?.data }
    await this.openSub(sub, () => this.ferrumnix.get(`/hosts/${encodeURIComponent(id)}/replicas`))
    const again = () => {
      clearTimeout(this.replTimer)
      this.replTimer = setTimeout(() => {
        if (!this.isConnected || this.sub !== sub) return
        if (document.hidden || this.run?.running) return again()
        this.openReplicas(id)
      }, 5000)
    }
    if (this.sub === sub && !sub.error && (sub.data?.some((p) => p.running) || Date.now() - (this.synced?.at || 0) < 60000)) again()
  }

  // covered: der Eintrag gehört zu einem schon gewählten Ordner darüber.
  covered(b, path) {
    return [...b.picked].some((p) => path.startsWith(p + '/'))
  }

  // browseHTML zeigt einen Ordner eines Snapshots; die Auswahl bleibt beim Wechsel des Ordners.
  browseHTML(sub) {
    const b = sub.browse
    const parts = b.path ? b.path.split('/') : []
    const crumb = (path, name, here) => (here ? `<strong>${esc(name)}</strong>` : `<button class="ftl-link" data-dir="${esc(path)}">${esc(name)}</button>`)
    const crumbs = [crumb('', sub.name, !parts.length), ...parts.map((x, i) => crumb(parts.slice(0, i + 1).join('/'), x, i === parts.length - 1))].join('<span class="dim">/</span>')
    const inside = !!b.path && (b.picked.has(b.path) || this.covered(b, b.path))
    const row = (x) => {
      const path = b.path ? b.path + '/' + x.name : x.name
      const name = x.dir ? `<button class="ftl-link" data-dir="${esc(path)}">${esc(x.name)}/</button>` : `<span>${esc(x.name)}</span>`
      return `<div class="ftl-pick"><input type="checkbox" data-pick="${esc(path)}" aria-label="${esc(x.name)}" ${inside || b.picked.has(path) ? 'checked' : ''} ${inside ? 'disabled' : ''}><span class="ftl-pick-name">${name}${x.link ? ` <span class="ftl-badge">${esc(this.t('ds.link'))}</span>` : ''}</span><span class="dim ftl-small">${x.dir || x.link ? '' : esc(bytes(x.size))}</span><span class="dim ftl-small">${esc(this.when(x.mtime * 1000))}</span></div>`
    }
    const list = b.error
      ? `<p class="error">${esc(b.error)}</p>`
      : !b.data
        ? `<p class="dim">${esc(this.t('loading'))}</p>`
        : !b.data.entries.length
          ? `<p class="dim">${esc(this.t('ds.emptyDir'))}</p>`
          : `<label class="ftl-pick dim"><input type="checkbox" data-pickall ${inside ? 'checked disabled' : ''}><span class="ftl-pick-name">${esc(this.t('ds.pickAll'))}</span></label>${b.data.entries.map(row).join('')}${b.data.truncated ? `<p class="dim ftl-small">${esc(this.t('ds.cut', { n: b.data.entries.length }))}</p>` : ''}`
    return `<div class="ftl-sub"><div class="ftl-actions"><button class="ftl-mini" data-allsnaps>${esc(this.t('ds.allSnaps'))}</button><strong>${esc(this.snapWhen(b.time))}</strong></div>
      <div class="ftl-crumbs">${crumbs}</div>
      <div class="ftl-picks">${list}</div>
      <div class="ftl-actions"><button class="accent" data-restore>${esc(this.t('ds.restore'))}</button><button class="ftl-mini" data-download>${esc(this.t('ds.download'))}</button><button class="ftl-mini" data-unpick>${esc(this.t('ds.clear'))}</button><span class="dim ftl-small" data-picked></span></div></div>`
  }

  async openDir(h, sub, path) {
    const b = sub.browse
    Object.assign(b, { path, data: null, error: '' })
    this.render()
    let data = null
    let error = ''
    try {
      data = await this.ferrumnix.get(`/hosts/${encodeURIComponent(h.id)}/shares/${encodeURIComponent(sub.name)}/files?snapshot=${encodeURIComponent(b.time)}&path=${encodeURIComponent(path)}`)
    } catch (err) {
      error = this.errText(err)
    }
    if (this.sub !== sub || sub.browse !== b || b.path !== path) return // inzwischen woanders
    Object.assign(b, { data, error })
    this.render()
  }

  wireBrowse(h) {
    const sub = this.sub
    const b = sub?.browse
    if (!b || !this.querySelector('[data-restore]')) return
    const on = (sel, fn) => this.querySelectorAll(sel).forEach((x) => x.addEventListener('click', () => fn(x)))
    const boxes = [...this.querySelectorAll('[data-pick]')]
    const all = this.querySelector('[data-pickall]')
    const button = this.querySelector('[data-restore]')
    const load = this.querySelector('[data-download]')
    // Nur Zahl und Häkchen auffrischen, sonst spränge die Liste bei jedem Klick.
    const show = () => {
      const list = [...b.picked]
      const tooMany = list.length > 500 || list.reduce((n, p) => n + new TextEncoder().encode(p).length + 30 + 39 * (p.split("'").length - 1), 0) >= 99 * 1024 // wie validRestore
      const free = boxes.filter((x) => !x.disabled)
      if (all && !all.disabled) {
        all.checked = free.length > 0 && free.every((x) => x.checked)
        all.indeterminate = !all.checked && free.some((x) => x.checked)
      }
      button.disabled = !list.length || tooMany || !!this.run?.running
      load.disabled = !list.length || tooMany || !!b.loading
      this.querySelector('[data-unpick]').hidden = !list.length
      this.querySelector('[data-picked]').textContent = tooMany ? this.t('ds.tooMany') : list.length ? this.t('ds.picked', { n: list.length }) : ''
    }
    const pick = (path, yes) => {
      if (!yes) return b.picked.delete(path)
      // Ein gewählter Ordner schließt ein, was darin schon einzeln gewählt war.
      for (const p of b.picked) if (p.startsWith(path + '/')) b.picked.delete(p)
      b.picked.add(path)
    }
    boxes.forEach((x) =>
      x.addEventListener('change', () => {
        pick(x.dataset.pick, x.checked)
        show()
      }),
    )
    all?.addEventListener('change', () => {
      boxes.forEach((x) => {
        x.checked = all.checked
        pick(x.dataset.pick, all.checked)
      })
      show()
    })
    on('[data-dir]', (x) => this.openDir(h, sub, x.dataset.dir))
    on('[data-allsnaps]', () => this.openShareSnaps(h, sub.name, true))
    on('[data-unpick]', () => {
      b.picked.clear()
      this.render()
    })
    // Das NAS prüft die Auswahl, dann lädt der Browser über einen kurzlebigen Link: eine Datei, wie
    // sie ist, sonst ein ZIP.
    on('[data-download]', async () => {
      b.loading = true
      show()
      try {
        const res = await this.ferrumnix.post(`/hosts/${encodeURIComponent(h.id)}/shares/${encodeURIComponent(sub.name)}/download`, { snapshot: b.time, paths: [...b.picked] })
        const a = document.createElement('a')
        a.href = `${this.ferrumnix.apiBase}/downloads/${encodeURIComponent(res.token)}`
        a.download = res.name
        document.body.append(a)
        a.click()
        a.remove()
      } catch (err) {
        this.error = this.errText(err)
      }
      b.loading = false
      if (this.sub === sub && sub.browse === b) this.render()
    })
    on('[data-restore]', async () => {
      const d = new Date()
      const two = (n) => String(n).padStart(2, '0')
      const folder = this.t('ds.restoreName', { date: `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}` })
      const paths = [...b.picked]
      if (!(await this.ferrumnix.confirm(this.t('ds.cRestore', { n: paths.length, when: this.snapWhen(b.time) }), { details: this.t('ds.cRestoreMore', { folder, name: sub.name }) }))) return
      this.action(h, { action: 'share.restore', name: sub.name, text: b.time, paths, folder })
    })
    show()
  }

  ruleURL(x, side) {
    const https = x[side + 'Https']
    const port = x[side + 'Port']
    return `${https ? 'https' : 'http'}://${x[side + 'Host'] || this.t('ds.anyHost')}${port === (https ? 443 : 80) ? '' : ':' + port}`
  }

  // ownRule: über diese Regel kommt der Browser gerade zu FerrumNix.
  ownRule(x) {
    return !!x?.fromHost && x.fromHost.toLowerCase() === location.hostname.toLowerCase()
  }

  proxyHTML(d) {
    const sub = this.sub?.kind === 'proxy' ? this.sub : null
    if (!d.proxy) return `<p class="dim ftl-small">${esc(this.t('ds.proxyFail'))}</p>`
    return `<div class="ftl-actions"><button class="ftl-mini ${sub && !sub.draft.uuid ? 'ftl-on' : ''}" data-rule="">${esc(this.t('ds.newRule'))}</button></div>
      ${sub && !sub.draft.uuid ? this.ruleForm(sub) : ''}
      ${d.proxy.map((x) => `<div class="ftl-item"><div class="ftl-item-main"><strong>${esc(x.name || x.fromHost)}</strong><span class="ftl-mono">${esc(this.ruleURL(x, 'from'))}</span><span class="dim ftl-small">${esc(this.t('ds.to'))} <span class="ftl-mono">${esc(this.ruleURL(x, 'to'))}</span></span>${x.access ? `<span class="ftl-badge">${esc(this.t('ds.access'))}</span>` : ''}</div>
        <div class="ftl-btns"><button class="ftl-mini ${sub?.draft.uuid === x.uuid ? 'ftl-on' : ''}" data-rule="${esc(x.uuid)}">${esc(this.t('ds.edit'))}</button><button class="ftl-mini" data-ruledel="${esc(x.uuid)}" ${this.run?.running ? 'disabled' : ''}>${esc(this.t('ds.del'))}</button></div></div>${sub?.draft.uuid === x.uuid ? this.ruleForm(sub) : ''}`).join('') || `<p class="dim">${esc(this.t('ds.proxyNone'))}</p>`}`
  }

  ruleForm(sub) {
    const v = sub.draft
    const side = (k) => `<label>${esc(this.t('ds.proto'))}<select name="${k}Https"><option value="1" ${v[k + 'Https'] ? 'selected' : ''}>HTTPS</option><option value="" ${v[k + 'Https'] ? '' : 'selected'}>HTTP</option></select></label>
      <label class="ftl-wide">${esc(this.t('ds.host'))}<input name="${k}Host" ${k === 'to' ? 'required' : `placeholder="${esc(this.t('ds.anyHost'))}"`} maxlength="253" pattern="(\\*\\.)?[A-Za-z0-9]([A-Za-z0-9.\\-]*[A-Za-z0-9])?" value="${esc(v[k + 'Host'])}" autocomplete="off" autocapitalize="off" spellcheck="false"></label>
      <label>${esc(this.t('ds.port'))}<input type="number" name="${k}Port" required min="1" max="65535" value="${esc(v[k + 'Port'])}"></label>`
    return `<form class="ftl-sub ftl-form ftl-guest" data-rule-form>
      <label>${esc(this.t('ds.rule'))}<input name="name" required maxlength="100" value="${esc(v.name)}" autocomplete="off"></label>
      <fieldset><legend>${esc(this.t('ds.from'))}</legend><div class="ftl-cols">${side('from')}</div>
      <label class="ftl-check"><input type="checkbox" name="hsts" ${v.hsts ? 'checked' : ''} ${v.fromHttps ? '' : 'disabled'}> ${esc(this.t('ds.hsts'))}</label></fieldset>
      <fieldset><legend>${esc(this.t('ds.to'))}</legend><div class="ftl-cols">${side('to')}</div>
      <label class="ftl-check"><input type="checkbox" name="websocket" ${v.websocket ? 'checked' : ''}> ${esc(this.t('ds.ws'))}</label>
      <label class="ftl-short">${esc(this.t('ds.timeout'))}<input type="number" name="timeout" required min="1" max="86400" value="${esc(v.timeout)}"></label></fieldset>
      ${v.headers?.length ? `<p class="dim ftl-small">${esc(this.t('ds.headers', { list: v.headers.join(', ') }))}</p>` : ''}${v.access ? `<p class="dim ftl-small">${esc(this.t('ds.accessNote'))}</p>` : ''}
      ${v.uuid ? '' : `<p class="dim ftl-small">${esc(this.t('ds.certHint'))}</p>`}
      <div class="ftl-actions"><button type="submit" class="accent" ${this.run?.running ? 'disabled' : ''}>${esc(this.t('save'))}</button><button type="button" class="ftl-mini" data-act="sub-close">${esc(this.t('cancel'))}</button></div>
    </form>`
  }

  wireDSM(h) {
    const each = (sel, fn) => this.querySelectorAll(sel).forEach((b) => b.addEventListener('click', () => fn(b)))
    const rule = (uuid) => this.current()?.data?.proxy?.find((x) => x.uuid === uuid)
    each('[data-sharesnaps]', (b) => this.openShareSnaps(h, b.dataset.sharesnaps))
    each('[data-browse]', (b) => {
      this.sub.browse = { time: b.dataset.browse, path: '', picked: new Set() }
      this.openDir(h, this.sub, '')
    })
    this.wireBrowse(h)
    this.wireDelSnaps(h)
    each('[data-sync]', async (b) => {
      const p = this.sub?.data?.find((x) => x.id === b.dataset.sync)
      if (!p || !(await this.ferrumnix.confirm(this.t('ds.cSync', { name: p.name, peer: this.peerName(p) })))) return
      this.synced = { id: p.id, at: Date.now() }
      this.action(h, { action: 'replica.sync', name: p.id })
    })
    each('[data-snapshare]', async (b) => {
      const note = await this.ferrumnix.ask(this.t('ds.snapNote'), '')
      if (note !== null && note !== undefined) this.action(h, { action: 'share.snapshot', name: b.dataset.snapshare, text: note.trim() })
    })
    each('[data-rule]', (b) => {
      const x = rule(b.dataset.rule)
      if (this.sub?.kind === 'proxy' && (this.sub.draft.uuid || '') === b.dataset.rule) this.sub = null
      else this.sub = { kind: 'proxy', draft: x ? { hsts: false, websocket: false, ...x } : { name: '', fromHttps: true, fromHost: '', fromPort: 443, hsts: false, toHttps: false, toHost: 'localhost', toPort: '', websocket: true, timeout: 60 } }
      this.render()
    })
    each('[data-ruledel]', async (b) => {
      const x = rule(b.dataset.ruledel)
      if (!x) return
      if (!(await this.ferrumnix.confirm(this.ownRule(x) ? this.t('ds.cSelfDel') : this.t('ds.cRule', { name: x.name || x.fromHost, from: this.ruleURL(x, 'from') }), { danger: true }))) return
      this.action(h, { action: 'proxy.delete', proxy: { uuid: x.uuid, etag: x.etag, name: x.name, fromHost: x.fromHost, toHost: x.toHost } })
    })
    const form = this.querySelector('[data-rule-form]')
    if (!form) return
    const sub = this.sub
    form.addEventListener('input', (e) => {
      const { name, type, value, checked } = e.target
      const v = sub.draft
      v[name] = type === 'checkbox' ? checked : name.endsWith('Https') ? !!value : value
      // Der übliche Port folgt dem Protokoll.
      if (name === 'fromHttps') {
        if (Number(v.fromPort) === (v.fromHttps ? 80 : 443)) form.elements.fromPort.value = v.fromPort = v.fromHttps ? 443 : 80
        form.elements.hsts.disabled = !v.fromHttps
      }
    })
    form.addEventListener('submit', async (e) => {
      e.preventDefault()
      const v = sub.draft
      const old = v.uuid ? rule(v.uuid) : null
      if (this.ownRule(old) && !(await this.ferrumnix.confirm(this.t('ds.cSelf')))) return
      sub.sent = true
      this.action(h, { action: 'proxy.save', proxy: { uuid: v.uuid, etag: v.etag, name: v.name.trim(), fromHttps: !!v.fromHttps, fromHost: v.fromHost.trim(), fromPort: Number(v.fromPort), hsts: !!v.hsts, toHttps: !!v.toHttps, toHost: v.toHost.trim(), toPort: Number(v.toPort), websocket: !!v.websocket, timeout: Number(v.timeout) } })
    })
  }

  openShareSnaps(h, name, keep = false) {
    if (!keep && this.sub?.kind === 'sharesnaps' && this.sub.name === name) {
      this.sub = null
      return this.render()
    }
    this.openSub({ kind: 'sharesnaps', name }, () => this.ferrumnix.get(`/hosts/${encodeURIComponent(h.id)}/shares/${encodeURIComponent(name)}/snapshots`))
  }

  tileHTML(h) {
    const on = new Set(h.tileFields)
    return `<p class="dim ftl-small">${esc(this.t('tl.hint'))}</p>
      <form class="ftl-form ftl-tile" data-tile>
        <label class="ftl-check"><input type="checkbox" name="show" ${h.tile?.hidden ? '' : 'checked'}> ${esc(this.t('tl.show'))}</label>
        <div class="ftl-fields">${Object.keys(T.en.tl.f).map((f) => `<label class="ftl-check"><input type="checkbox" name="f" value="${f}" ${on.has(f) ? 'checked' : ''}> ${esc(this.t('tl.f.' + f))}</label>`).join('')}</div>
        <label class="ftl-check"><input type="checkbox" name="all"> ${esc(this.t('tl.all'))}</label>
        <div class="ftl-actions"><button type="submit" class="accent">${esc(this.t('save'))}</button><span class="dim ftl-small" data-saved></span></div>
      </form>`
  }

  runTitle(run) {
    const [group, verb] = run.action.split('.')
    if (!verb) return this.t(run.action)
    const ns = { container: 'dk', project: 'dk', images: 'dk', volume: 'dk', guest: 'px', package: 'ds', share: 'ds', replica: 'ds', proxy: 'ds' }[group]
    const key = { snapshot: 'newSnap', delsnapshot: 'del', create: 'newProject', wipe: 'removeProject', save: 'proxy', delete: 'del' }[verb] || verb
    return this.t(ns + '.' + key) + (run.target ? ': ' + run.target : '')
  }

  // wirePart verbindet die Knöpfe des offenen Bereichs.
  wirePart(h) {
    const id = encodeURIComponent(h.id)
    const each = (sel, fn) => this.querySelectorAll(sel).forEach((b) => b.addEventListener('click', () => fn(b)))
    each('[data-act="reload"]', () => this.loadPart())
    this.querySelectorAll('[data-view]').forEach((a) =>
      a.addEventListener('click', (e) => {
        if (e.ctrlKey || e.metaKey || e.shiftKey || e.button) return // neuer Tab
        e.preventDefault()
        this.go(`hosts/${h.id}/${this.tab()}${a.dataset.view ? '/' + a.dataset.view : ''}`)
      }),
    )
    each('[data-unit]', (b) => this.openUnit(h, b.dataset.unit))
    this.querySelectorAll('[data-goto-unit]').forEach((a) =>
      a.addEventListener('click', (e) => {
        e.preventDefault()
        this.wantUnit = a.dataset.gotoUnit
        this.go(`hosts/${h.id}/services/units`)
      }),
    )
    each('[data-range]', (b) => {
      this.range = b.dataset.range
      this.loadPart()
    })
    this.wireCharts()
    each('[data-act="health"]', async () => {
      this.healthBusy = true
      this.healthError = ''
      this.render()
      try {
        Object.assign(h, await this.ferrumnix.post(`/hosts/${id}/health`))
      } catch (err) {
        this.healthError = this.errText(err)
      }
      this.healthBusy = false
      this.render()
    })
    const plan = this.querySelector('[data-plan]')
    plan?.addEventListener('input', () => (plan.dataset.touched = '1'))
    plan?.addEventListener('submit', async (e) => {
      e.preventDefault()
      const d = new FormData(plan)
      const [node, guestType, guestId] = String(d.get('guest') || '').split('|')
      const saved = this.querySelector('[data-saved]')
      const body = { auto: d.get('auto') === 'on', from: d.get('from') || '', to: d.get('to') || '', days: d.getAll('day').map(Number), reboot: d.get('reboot') === 'on', snapshot: d.get('snapshot') === 'on', keep: Number(d.get('keep')) || 3 }
      // Ein Gast wird nur gemerkt, wenn er gebraucht wird: ein Vorschlag allein ist keine Wahl.
      if (body.snapshot) Object.assign(body, { node: node || '', guestType: guestType || '', guestId: Number(guestId) || 0 })
      try {
        Object.assign(h, await this.ferrumnix.api('PUT', `/hosts/${id}/updates`, body))
        saved.textContent = this.t('pl.saved')
      } catch (err) {
        saved.textContent = this.errText(err)
      }
    })
    this.querySelector('[data-alerts]')?.addEventListener('submit', async (e) => {
      e.preventDefault()
      const d = new FormData(e.target)
      const on = (k) => d.get(k) === 'on'
      const saved = this.querySelector('[data-saved]')
      const limit = (k) => (on(k + 'On') ? Number(d.get(k)) || 0 : 0)
      // Grenzen von Laufwerken, die gerade nicht zu sehen sind, bleiben erhalten.
      const drives = { ...(h.alertsNow.drives || {}) }
      for (const f of e.target.querySelectorAll('[data-drive]')) {
        if (Number(f.value)) drives[f.dataset.drive] = Number(f.value)
        else delete drives[f.dataset.drive]
      }
      try {
        Object.assign(h, await this.ferrumnix.api('PUT', `/hosts/${id}/alerts`, { down: on('down'), services: on('services'), health: on('health'), images: h.status?.probe?.docker ? on('images') : h.alertsNow.images, containersOff: h.status?.probe?.docker ? !on('containers') : !!h.alertsNow.containersOff, disk: limit('disk'), cpu: limit('cpu'), memory: limit('memory'), minutes: Number(d.get('minutes')) || 0, updatesOff: !on('updates'), hotOff: !on('hot'), hotHdd: Number(d.get('hotHdd')) || 0, hotNvme: Number(d.get('hotNvme')) || 0, hotMinutes: Number(d.get('hotMinutes')) || 0, drives, all: on('all') }))
        saved.textContent = this.t('al.saved')
      } catch (err) {
        saved.textContent = this.errText(err)
      }
    })
    each('[data-sort]', (b) => {
      this.procSort = b.dataset.sort
      this.render()
    })
    each('[data-do]', async (b) => {
      if (b.dataset.ask && !(await this.ferrumnix.confirm(b.dataset.ask))) return
      this.action(h, JSON.parse(b.dataset.do))
    })
    each('[data-logs]', (b) => this.openSub({ kind: 'logs', name: b.dataset.logs }, async () => (await this.ferrumnix.get(`/hosts/${id}/containers/${encodeURIComponent(b.dataset.logs)}/logs`)).log || ' '))
    this.querySelector('[data-act="live"]')?.addEventListener('click', () => {
      this.sub.live = !this.sub.live
      this.render()
    })
    this.followLog(h)
    each('[data-files]', (b) => {
      if (this.sub?.kind === 'files' && this.sub.name === b.dataset.files) return this.querySelector('[data-act="file-close"]')?.click()
      this.openSub({ kind: 'files', name: b.dataset.files, i: 0 }, () => this.ferrumnix.get(`/hosts/${id}/projects/${encodeURIComponent(b.dataset.files)}/files`))
    })
    if (this.sub?.kind === 'files') this.wireFiles(h)
    this.wireDocker(h)
    this.wireDSM(h)
    each('[data-act="images"]', async () => {
      this.imagesBusy = true
      this.error = ''
      this.render()
      try {
        Object.assign(h, await this.ferrumnix.post(`/hosts/${id}/images`))
      } catch (err) {
        this.error = this.errText(err)
      }
      this.imagesBusy = false
      this.render()
    })
    const guest = (gid) => this.current()?.data?.guests?.find((g) => g.id === Number(gid))
    each('[data-term-in]', (b) => this.go('hosts/' + h.id + '/terminal/' + b.dataset.termIn))
    each('[data-guest-set]', (b) => this.openGuest(h, guest(b.dataset.guestSet), 'set'))
    each('[data-guest-clone]', (b) => this.openGuest(h, guest(b.dataset.guestClone), 'clone'))
    this.wireGuest(h)
    each('[data-snaps]', (b) => this.openSnaps(h, guest(b.dataset.snaps)))
    each('[data-newsnap]', async (b) => {
      const g = guest(b.dataset.newsnap)
      const d = new Date()
      const two = (n) => String(n).padStart(2, '0')
      const name = await this.ferrumnix.ask(this.t('px.snapName'), `s${d.getFullYear()}${two(d.getMonth() + 1)}${two(d.getDate())}_${two(d.getHours())}${two(d.getMinutes())}`)
      if (name) this.action(h, { action: 'guest.snapshot', type: g.type, id: g.id, name: name.trim() })
    })
    each('[data-backup]', async (b) => {
      const g = guest(b.dataset.backup)
      const stores = (this.area.data.storage || []).filter((x) => x.backup && x.active)
      if (!stores.length) {
        this.error = this.t('px.noStorage')
        return this.render()
      }
      const pick = await this.ferrumnix.choose(this.t('px.backup'), this.t('px.chooseStorage', { name: g.name || g.id }), stores.map((x) => `${x.name} (${this.t('freeOf', { free: bytes(x.total - x.used), total: bytes(x.total) })})`))
      if (stores[pick]) this.action(h, { action: 'guest.backup', type: g.type, id: g.id, storage: stores[pick].name })
    })
    const log = this.querySelector('.ftl-log')
    if (log) log.scrollTop = log.scrollHeight
    this.querySelector('[data-tile]')?.addEventListener('submit', async (e) => {
      e.preventDefault()
      const d = new FormData(e.target)
      const saved = this.querySelector('[data-saved]')
      try {
        const res = await this.ferrumnix.api('PUT', `/hosts/${id}/tile`, { hidden: d.get('show') !== 'on', fields: d.getAll('f'), all: d.get('all') === 'on' })
        Object.assign(h, res)
        saved.textContent = this.t('tl.saved')
      } catch (err) {
        saved.textContent = this.errText(err)
      }
    })
  }

  openSnaps(h, g, keep = false) {
    if (!g) return
    if (!keep && this.sub?.kind === 'snapshots' && this.sub.guest === g.id) {
      this.sub = null
      return this.render()
    }
    this.openSub({ kind: 'snapshots', guest: g.id }, () => this.ferrumnix.get(`/hosts/${encodeURIComponent(h.id)}/guests/${g.type}/${g.id}/snapshots`))
  }

  // openSub klappt Log oder Snapshots unter einem Eintrag auf; derselbe Knopf schließt ein Log.
  async openSub(sub, fetch) {
    if (sub.kind === 'logs' && this.sub?.kind === 'logs' && this.sub.name === sub.name) {
      this.sub = null
      return this.render()
    }
    this.sub = sub
    this.render()
    try {
      sub.data = await fetch()
    } catch (err) {
      sub.error = this.errText(err)
    }
    if (this.sub === sub) this.render()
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
    const req = typeof action === 'string' ? { action } : action
    this.error = ''
    try {
      this.run = await this.ferrumnix.post('/hosts/' + encodeURIComponent(h.id) + '/actions', req)
      this.run.own = /^project\./.test(req.action) && !!h.status?.probe?.ownProjects?.includes(req.name)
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
        const res = await this.ferrumnix.get('/runs/' + this.run.id)
        if (!this.run) return
        this.run = { ...res, own: this.run.own }
      } catch {
        // Beim Neustart des Plugins geht die Ausgabe verloren; dann einfach aufhören.
        this.run = { ...this.run, running: false, lost: true }
      }
      if (!this.run) return
      if (!this.run.running) {
        // Nach einem Fehler bleibt die Auswahl aus dem Snapshot stehen.
        if (this.run.ok && this.run.action === 'share.restore') this.sub?.browse?.picked.clear()
        await this.load(true)
        // Was die Aktion geändert hat, im offenen Bereich gleich zeigen.
        if (this.current()) await this.loadPart()
        // Proxmox frischt seine Liste der Gäste nur alle paar Sekunden auf: noch einmal holen.
        if (String(this.run?.action).startsWith('guest.')) {
          clearTimeout(this.lagTimer)
          this.lagTimer = setTimeout(() => {
            if (this.isConnected && this.tab() === 'proxmox' && !['set', 'clone'].includes(this.sub?.kind)) this.loadPart()
          }, 12000)
        }
        // Ein abgeschicktes Formular schließt sich nur bei Erfolg; sonst bleibt die Eingabe stehen.
        if (this.sub?.sent) {
          if (this.run?.ok) this.sub = null
          else this.sub.sent = false
          this.render()
        }
        const here = this.hostById(this._path.split('/')[1])
        // Beim Stöbern in einem Snapshot bleibt der Ordner offen.
        if (this.sub?.kind === 'sharesnaps' && !this.sub.browse && here) this.openShareSnaps(here, this.sub.name, true)
        if (this.sub?.kind === 'snapshots') {
          const g = this.current()?.data?.guests?.find((x) => x.id === this.sub.guest)
          this.openSnaps(this.hostById(this._path.split('/')[1]), g, true)
        }
      } else this.render()
      this.pollRun()
    }, 1500)
  }

  // --- Terminal ---

  // termTarget ist, worin das Terminal der offenen Seite läuft.
  termTarget() {
    const p = this._path.split('/')
    return { host: p[1], kind: p[3] || '', name: decodeURIComponent(p[4] || '') }
  }

  termKey() {
    return this._path.split('/').slice(1).join('/')
  }

  terminalHTML(h) {
    const at = this.termTarget()
    const where = at.kind === 'docker' ? this.t('tm.inDocker', { c: at.name }) : at.kind === 'lxc' ? this.t('tm.inLxc', { c: at.name }) : ''
    const keys = [['Esc', 'esc'], ['Tab', 'tab'], [this.tr === T.de ? 'Strg' : 'Ctrl', 'ctrl'], ['Alt', 'alt'], ['\u2190', 'left'], ['\u2193', 'down'], ['\u2191', 'up'], ['\u2192', 'right'], ['|', '|'], ['/', '/'], ['-', '-'], ['~', '~']]
    // Jeder Server behält seine Farbe, damit ein falsches Fenster auffällt.
    const hue = [...h.id].reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 360, 7)
    return `<div class="ftl-term">
      <div class="ftl-term-host" style="--hue:${hue}"><strong>${esc(h.name)}</strong><span class="ftl-mono">${esc(h.user)}@${esc(h.address)}</span>${where ? `<span>${esc(where)}</span>` : ''}${this.runsCore(h) ? `<span class="ftl-badge warn">${esc(this.t('ownHere'))}</span>` : ''}</div>
      <div class="ftl-actions"><span class="ftl-state"><span class="ftl-dot" data-term-dot></span><span data-term-state role="status"></span></span>${where ? `<button class="ftl-mini" data-act="term-host">${esc(this.t('tm.toHost'))}</button>` : ''}<span class="ftl-grow"></span>
        <button class="ftl-mini" data-act="term-small" title="${esc(this.t('tm.smaller'))}" aria-label="${esc(this.t('tm.smaller'))}">A-</button><button class="ftl-mini" data-act="term-large" title="${esc(this.t('tm.larger'))}" aria-label="${esc(this.t('tm.larger'))}">A+</button>
        <button class="ftl-mini" data-act="term-copy">${esc(this.t('tm.copy'))}</button><button class="ftl-mini" data-act="term-paste">${esc(this.t('tm.paste'))}</button>
        <button class="ftl-mini" data-act="term-again" hidden></button><button class="ftl-mini" data-act="term-quit">${esc(this.t('tm.quit'))}</button></div>
      <div data-term></div>
      <div class="ftl-keys" role="toolbar" aria-label="${esc(this.t('tm.keys'))}">${keys.map(([label, k]) => `<button type="button" class="ftl-mini" data-key="${esc(k)}">${esc(label)}</button>`).join('')}</div>
      <p class="dim ftl-small">${esc(this.t('tm.hint', { user: h.user }))}</p></div>`
  }

  // wireTerminal hängt das laufende Terminal in die frisch gezeichnete Seite oder öffnet es.
  wireTerminal(h) {
    const box = this.querySelector('[data-term]')
    if (!box) return
    if (!this.term) this.openTerminal(h)
    const term = this.term
    box.append(term.el)
    const on = (act, fn) => this.querySelector(`[data-act="${act}"]`)?.addEventListener('click', fn)
    on('term-host', () => this.go('hosts/' + h.id + '/terminal'))
    on('term-small', () => this.termFont(-1))
    on('term-large', () => this.termFont(1))
    on('term-again', () => this.connectTerminal(term))
    on('term-copy', async () => {
      // Ohne Auswahl: was gerade zu sehen ist.
      let text = term.xt.getSelection()
      if (!text) {
        const b = term.xt.buffer.active
        text = Array.from({ length: term.xt.rows }, (_, i) => b.getLine(b.viewportY + i)?.translateToString(true) || '').join('\n').trimEnd()
      }
      try {
        await navigator.clipboard.writeText(text)
        this.termState(term, term.state, this.t('tm.copied'))
        setTimeout(() => this.termState(term, term.state), 1500)
      } catch {
        await this.ferrumnix.ask(this.t('tm.copy'), text)
      }
      term.xt.focus()
    })
    on('term-paste', async () => {
      let text
      try {
        text = await navigator.clipboard.readText()
      } catch {
        text = await this.ferrumnix.ask(this.t('tm.pasteAsk'), '')
      }
      if (text) term.xt.paste(text)
      term.xt.focus()
    })
    on('term-quit', async () => {
      if (term.state === 'open' && !(await this.ferrumnix.confirm(this.t('tm.cQuit')))) return
      if (term.ws?.readyState === 1) term.ws.send(JSON.stringify({ type: 'close' }))
    })
    this.querySelectorAll('[data-key]').forEach((b) => {
      // Der Druck darf der Eingabe den Fokus nicht nehmen, sonst klappt die Tastatur des Handys zu.
      b.addEventListener('pointerdown', (e) => e.preventDefault())
      b.addEventListener('click', () => this.termKeyPress(term, b.dataset.key))
    })
    this.termState(term, term.state)
    term.refit()
  }

  termKeyPress(term, key) {
    if (key === 'ctrl' || key === 'alt') {
      term.mod = term.mod === key ? '' : key
      this.termState(term, term.state)
    } else {
      const arrow = { up: 'A', down: 'B', right: 'C', left: 'D' }[key]
      const seq = arrow ? (term.xt.modes.applicationCursorKeysMode ? '\x1bO' : '\x1b[') + arrow : { esc: '\x1b', tab: '\t' }[key] || key
      term.type(seq)
    }
    term.xt.focus()
  }

  termFont(step) {
    const size = Math.min(24, Math.max(9, this.term.xt.options.fontSize + step))
    this.term.xt.options.fontSize = size
    try {
      localStorage.setItem('fnx-term-font', String(size))
    } catch {
      // ohne Speicher gilt die Größe bis zum Verlassen der Seite
    }
    this.term.refit()
    this.term.xt.focus()
  }

  openTerminal(h) {
    termLib ??= { Terminal: loadTerminal(), FitAddon: loadFit() }
    const css = getComputedStyle(this)
    const color = (name, def) => css.getPropertyValue(name).trim() || def
    const dark = matchesDark(color('--bg', '#0d1117'))
    let size = 14
    try {
      size = Number(localStorage.getItem('fnx-term-font')) || 14
    } catch {
      // siehe termFont
    }
    const el = document.createElement('div')
    el.className = 'ftl-xterm'
    const xt = new termLib.Terminal({ fontFamily: color('--font-mono', 'monospace'), fontSize: size, cursorBlink: true, scrollback: 5000, macOptionIsMeta: true,
      theme: { background: color('--input', dark ? '#0d1117' : '#ffffff'), foreground: color('--text', dark ? '#e6edf3' : '#1f2328'), cursor: color('--accent', '#F08A1A'), selectionBackground: '#88888866', ...(dark ? {} : lightColors) } })
    const fit = new termLib.FitAddon()
    xt.loadAddon(fit)
    // Die Schrift muss da sein, ehe das Terminal seine Zellen misst, sonst ist die letzte Spalte
    // abgeschnitten. Kommt sie nicht, geht es nach kurzer Zeit mit der Ersatzschrift weiter.
    let fontReady = false
    const family = size + 'px ' + color('--font-mono', 'monospace')
    const fonts = Promise.all([family, 'bold ' + family].map((f) => document.fonts?.load?.(f))).catch(() => {})
    Promise.race([fonts, new Promise((done) => setTimeout(done, 2000))]).then(() => {
      fontReady = true
      term.refit()
    })
    const term = { key: this.termKey(), at: this.termTarget(), el, xt, state: '', mod: '', ws: null, tries: 0, everOpen: false, left: false }
    this.term = term
    try {
      term.session = sessionStorage.getItem('fnx-term-' + term.key) || ''
    } catch {
      term.session = ''
    }
    const send = (data) => !term.replaying && term.ws?.readyState === 1 && term.ws.send(new TextEncoder().encode(data))
    term.type = (data) => {
      // Strg und Alt der Leiste gelten für die nächste Taste.
      if (term.mod === 'ctrl' && data.length === 1) {
        const c = data.toUpperCase().charCodeAt(0)
        if (c >= 64 && c < 96) data = String.fromCharCode(c - 64)
        else if (data === ' ') data = '\0'
      } else if (term.mod === 'alt') data = '\x1b' + data
      if (term.mod) {
        term.mod = ''
        this.termState(term, term.state)
      }
      send(data)
    }
    xt.onData(term.type)
    xt.onBinary((data) => !term.replaying && term.ws?.readyState === 1 && term.ws.send(Uint8Array.from(data, (c) => c.charCodeAt(0))))
    xt.onResize(({ cols, rows }) => term.ws?.readyState === 1 && term.ws.send(JSON.stringify({ type: 'resize', cols, rows })))
    xt.attachCustomKeyEventHandler((e) => {
      // Strg+V fügt über den Browser ein, Strg+C kopiert eine Auswahl; ohne Auswahl bricht es ab.
      const mod = e.ctrlKey || e.metaKey
      if (mod && !e.altKey && e.key.toLowerCase() === 'v') return false
      if (mod && !e.altKey && e.key.toLowerCase() === 'c' && xt.hasSelection()) {
        if (e.type === 'keydown') navigator.clipboard?.writeText(xt.getSelection()).then(() => xt.clearSelection(), () => {})
        return !navigator.clipboard
      }
      return true
    })
    term.refit = () => {
      cancelAnimationFrame(term.raf)
      term.raf = requestAnimationFrame(() => {
        if (!el.isConnected || !fontReady) return
        if (!term.opened) {
          term.opened = true
          xt.open(el)
          this.connectTerminal(term)
          if (!matchMedia('(pointer: coarse)').matches) xt.focus()
        }
        // Mit offener Bildschirmtastatur bleibt nur der Platz darüber.
        const vv = window.visualViewport
        const small = vv && vv.height < window.innerHeight * 0.8
        el.style.height = small ? Math.max(140, vv.height - 190) + 'px' : ''
        fit.fit()
        if (small) el.parentElement?.scrollIntoView({ block: 'start' })
      })
    }
    term.watch = new ResizeObserver(() => term.refit())
    term.watch.observe(el)
    window.visualViewport?.addEventListener('resize', term.refit)
    term.wake = () => {
      if (!document.hidden && term.state === 'lost') this.connectTerminal(term)
    }
    document.addEventListener('visibilitychange', term.wake)
    window.addEventListener('online', term.wake)
  }

  // connectTerminal hängt sich an die gemerkte Sitzung an oder öffnet eine neue.
  connectTerminal(term) {
    clearTimeout(term.retry)
    if (term.left || (term.ws && term.ws.readyState < 2)) return
    if (['end', 'error'].includes(term.state)) term.xt.reset()
    this.termState(term, term.everOpen && term.state === 'lost' ? 'lost' : 'connecting')
    const q = new URLSearchParams({ cols: term.xt.cols, rows: term.xt.rows, kind: term.at.kind, name: term.at.name, session: term.session })
    const ws = new WebSocket(this.ferrumnix.wsUrl(`hosts/${encodeURIComponent(term.at.host)}/terminal?${q}`))
    ws.binaryType = 'arraybuffer'
    term.ws = ws
    const remember = (id) => {
      term.session = id
      try {
        if (id) sessionStorage.setItem('fnx-term-' + term.key, id)
        else sessionStorage.removeItem('fnx-term-' + term.key)
      } catch {
        // ohne Speicher gibt es nach dem Verlassen eine neue Sitzung
      }
    }
    ws.onmessage = (e) => {
      if (term.ws !== ws) return
      if (typeof e.data !== 'string') {
        // Die nachgereichte Ausgabe kann Fragen an das Terminal enthalten (etwa nach der Lage der
        // Schreibmarke). Sie sind längst beantwortet; eine zweite Antwort stünde als Eingabe in der Shell.
        if (!term.replay) return term.xt.write(new Uint8Array(e.data))
        term.replay = false
        term.replaying = true
        return term.xt.write(new Uint8Array(e.data), () => (term.replaying = false))
      }
      const m = JSON.parse(e.data)
      if (m.type === 'ready') {
        // Die Ausgabe der Sitzung kommt noch einmal ganz.
        term.xt.reset()
        term.replay = !!m.resumed
        term.replaying = false
        term.tries = 0
        term.everOpen = true
        remember(m.id)
        this.termState(term, 'open')
        ws.send(JSON.stringify({ type: 'resize', cols: term.xt.cols, rows: term.xt.rows }))
      } else if (m.type === 'end') {
        remember('')
        this.termState(term, 'end', this.t(m.lost ? 'tm.endedLost' : 'tm.ended'))
      } else if (m.type === 'taken') this.termState(term, 'taken')
      else if (m.type === 'error') {
        remember('')
        this.termState(term, 'error', this.tr.err[m.error] || m.error)
      }
    }
    ws.onclose = () => {
      if (term.ws !== ws || term.left || ['end', 'taken', 'error'].includes(term.state)) return
      term.tries++
      if (!term.everOpen && term.tries >= 2) return this.termState(term, 'error', this.t('tm.proxy'))
      this.termState(term, 'lost')
      term.retry = setTimeout(() => !document.hidden && this.connectTerminal(term), Math.min(15000, 500 * 2 ** term.tries))
    }
  }

  // termState zeigt den Zustand, ohne die Seite neu zu zeichnen.
  termState(term, state, text = '') {
    if (text && state !== 'open') term.note = text
    else if (state !== term.state) term.note = ''
    term.state = state
    if (this.term !== term) return
    const label = this.querySelector('[data-term-state]')
    if (!label) return
    label.textContent = text || term.note || (state ? this.t('tm.' + (state === 'end' ? 'ended' : state)) : '')
    this.querySelector('[data-term-dot]').className = 'ftl-dot ' + (state === 'open' ? 'ok' : state === 'error' ? 'error' : ['lost', 'taken'].includes(state) ? 'warning' : '')
    const again = this.querySelector('[data-act="term-again"]')
    again.hidden = !['end', 'error', 'taken'].includes(state)
    again.textContent = this.t(state === 'taken' ? 'tm.here' : 'tm.again')
    this.querySelector('[data-act="term-quit"]').disabled = state !== 'open'
    this.querySelectorAll('[data-key="ctrl"], [data-key="alt"]').forEach((b) => b.classList.toggle('ftl-on', b.dataset.key === term.mod))
  }

  // leaveTerminal löst den Browser; die Sitzung wartet im Plugin noch eine Weile.
  leaveTerminal() {
    const term = this.term
    if (!term) return
    this.term = null
    term.left = true
    clearTimeout(term.retry)
    cancelAnimationFrame(term.raf)
    term.watch.disconnect()
    window.visualViewport?.removeEventListener('resize', term.refit)
    document.removeEventListener('visibilitychange', term.wake)
    window.removeEventListener('online', term.wake)
    term.ws?.close()
    term.xt.dispose()
    term.el.remove()
  }

  // --- Formular ---

  async openForm(h) {
    this.form = h
      ? { id: h.id, name: h.name, address: h.address, port: h.port, user: h.user, auth: h.auth, password: '', hostKey: '', fingerprint: '', confirmed: false, keep: true, tags: (h.tags || []).join(', ') }
      : { name: '', address: '', port: 22, user: '', auth: 'key', password: '', hostKey: '', fingerprint: '', confirmed: false, tags: '' }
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
        <label>${esc(this.t('tags'))}<input name="tags" value="${esc(f.tags)}" placeholder="${esc(this.t('tagsHint'))}" autocomplete="off"></label>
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
      f.tags = d.get('tags') || ''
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
    const body = { name: f.name, address: f.address, port: f.port, user: f.user, auth: f.auth, tags: f.tags.split(','), hostKey: f.keep ? '' : f.hostKey, password: f.auth === 'password' ? f.password : '' }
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
      ferrumtix-linux .ftl-dot.ok { background: var(--ok, #22c55e); }
      ferrumtix-linux .ftl-dot.warning { background: var(--warn, #d29922); }
      ferrumtix-linux .ftl-dot.error { background: var(--danger, #e5484d); }
      ferrumtix-linux span.error { margin: 0; } /* FerrumNix gibt .error unten Abstand, gedacht für Meldungen */
      ferrumtix-linux .ftl-mono { font-family: var(--mono, ui-monospace, monospace); font-size: 0.85em; }
      ferrumtix-linux .ftl-small { font-size: 0.85rem; }
      ferrumtix-linux .ftl-sum { display: flex; flex-direction: column; gap: 6px; font-size: 0.9rem; }
      ferrumtix-linux .ftl-badges { display: flex; gap: 6px; flex-wrap: wrap; }
      ferrumtix-linux .ftl-badge { font-size: 0.78rem; padding: 2px 8px; border-radius: 999px; background: var(--surface-2); }
      ferrumtix-linux .ftl-badge.warn { color: var(--warn, #d29922); }
      ferrumtix-linux .ftl-badge.err, ferrumtix-linux .ftl-err { color: var(--danger, #e5484d); }
      ferrumtix-linux .ftl-row { display: flex; align-items: center; gap: 8px; font-size: 0.85rem; }
      ferrumtix-linux .ftl-lbl { width: 90px; flex: none; color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      ferrumtix-linux .ftl-bar { flex: 1; height: 6px; border-radius: 3px; background: var(--surface-2); overflow: hidden; min-width: 60px; max-width: 260px; }
      ferrumtix-linux .ftl-bar > span { display: block; height: 100%; background: var(--accent); }
      ferrumtix-linux .ftl-bar > span.warning { background: var(--warn, #d29922); }
      ferrumtix-linux .ftl-bar > span.error { background: var(--danger, #e5484d); }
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
      ferrumtix-linux .ftl-detail { max-width: 1100px; }
      ferrumtix-linux .ftl-tabs { display: flex; gap: 2px; overflow-x: auto; border-bottom: 1px solid var(--border); margin: 0 -4px; }
      ferrumtix-linux .ftl-tabs button { flex: none; background: none; border: none; border-bottom: 2px solid transparent; border-radius: 0; padding: 8px 12px; color: var(--text-dim); }
      ferrumtix-linux .ftl-tabs button.on { color: var(--text); border-bottom-color: var(--accent); }
      ferrumtix-linux .ftl-mini { padding: 4px 10px; font-size: 0.82rem; }
      /* Neben dem Hauptknopf eines Formulars sind alle Knöpfe gleich hoch. */
      ferrumtix-linux .ftl-actions:has(> button.accent) > .ftl-mini { padding: 9px 16px; font-size: inherit; }
      ferrumtix-linux .ftl-mini.ftl-on { border-color: var(--accent); color: var(--accent); }
      ferrumtix-linux .ftl-tw { overflow-x: auto; }
      ferrumtix-linux .ftl-table { width: 100%; border-collapse: collapse; font-size: 0.88rem; }
      ferrumtix-linux .ftl-table th { text-align: left; font-weight: 500; color: var(--text-dim); }
      ferrumtix-linux .ftl-table th, ferrumtix-linux .ftl-table td { padding: 5px 14px 5px 0; border-bottom: 1px solid var(--border); vertical-align: top; white-space: nowrap; }
      ferrumtix-linux .ftl-table td:last-child { white-space: normal; padding-right: 0; }
      ferrumtix-linux .ftl-cmd { display: block; min-width: 220px; overflow-wrap: anywhere; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
      ferrumtix-linux .ftl-state { display: inline-flex; align-items: center; gap: 8px; }
      ferrumtix-linux .ftl-item { display: flex; align-items: center; gap: 8px 14px; flex-wrap: wrap; padding: 8px 0; border-bottom: 1px solid var(--border); }
      ferrumtix-linux .ftl-item-main { display: flex; align-items: center; gap: 4px 12px; flex-wrap: wrap; flex: 1 1 320px; min-width: 0; overflow-wrap: anywhere; }
      ferrumtix-linux .ftl-btns { display: flex; gap: 6px; flex-wrap: wrap; }
      ferrumtix-linux .ftl-sub { margin-left: 18px; padding: 4px 0 8px 12px; border-left: 2px solid var(--border); }
      ferrumtix-linux .ftl-ul { margin: 0; padding-left: 18px; font-size: 0.88rem; }
      ferrumtix-linux .ftl-tile { padding: 0; }
      ferrumtix-linux .ftl-tile input[type=checkbox] { width: auto; margin: 0; }
      ferrumtix-linux .ftl-editor { width: 100%; box-sizing: border-box; font-family: var(--font-mono, ui-monospace, monospace); font-size: 0.85rem; line-height: 1.5; white-space: pre; overflow: auto; resize: vertical; tab-size: 2; }
      ${this.tab() === 'terminal' ? terminalCSS : ''}
      ferrumtix-linux .ftl-detail:has(.ftl-term) { max-width: none; }
      ferrumtix-linux .ftl-term { display: flex; flex-direction: column; gap: 10px; min-width: 0; }
      ferrumtix-linux .ftl-term p { margin: 0; }
      ferrumtix-linux .ftl-term-host { --host: hsl(var(--hue) 75% 50%); display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; margin-bottom: 8px; padding: 8px 12px; border-left: 4px solid var(--host); border-radius: 8px; background: color-mix(in srgb, var(--host) 14%, transparent); }
      ferrumtix-linux .ftl-term-host strong { font-size: 1.15rem; color: var(--text); overflow-wrap: anywhere; }
      ferrumtix-linux .ftl-term .ftl-actions { align-items: center; }
      ferrumtix-linux .ftl-xterm { height: clamp(260px, calc(100dvh - 420px), 900px); min-width: 0; overflow: hidden; background: var(--input); border: 1px solid var(--border); border-radius: 8px; box-sizing: content-box; }
      /* Der Abstand gehört an .xterm: nur dort zieht ihn die Rechnung der Zeilen ab. */
      ferrumtix-linux .ftl-xterm > .xterm { height: 100%; padding: 8px; box-sizing: border-box; }
      ferrumtix-linux .ftl-keys { display: none; gap: 6px; overflow-x: auto; }
      ferrumtix-linux .ftl-keys button { min-width: 42px; min-height: 38px; flex: none; touch-action: manipulation; }
      @media (pointer: coarse), (max-width: 900px) { ferrumtix-linux .ftl-keys { display: flex; } }
      ferrumtix-linux .ftl-in { margin-left: 26px; }
      ferrumtix-linux .ftl-item + .ftl-actions { margin-top: 10px; }
      ferrumtix-linux .ftl-last { justify-content: flex-end; margin-top: 16px; }
      ferrumtix-linux .ftl-box { margin: 0; width: auto; flex: none; }
      ferrumtix-linux .ftl-crumbs { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 6px; margin: 10px 0 6px; overflow-wrap: anywhere; }
      ferrumtix-linux .ftl-link { background: none; border: none; padding: 2px 0; min-height: 0; color: var(--accent); cursor: pointer; text-align: left; font: inherit; overflow-wrap: anywhere; }
      ferrumtix-linux .ftl-link:hover { text-decoration: underline; }
      ferrumtix-linux .ftl-picks { max-height: 55vh; overflow: auto; margin-bottom: 10px; }
      ferrumtix-linux .ftl-pick { display: grid; grid-template-columns: auto minmax(0, 1fr) auto auto; align-items: center; gap: 4px 12px; padding: 5px 6px 5px 2px; margin: 0; border-bottom: 1px solid var(--border); font-size: inherit; }
      ferrumtix-linux .ftl-pick input { margin: 0; width: auto; }
      ferrumtix-linux .ftl-pick-name { overflow-wrap: anywhere; }
      @media (max-width: 600px) { ferrumtix-linux .ftl-pick { grid-template-columns: auto minmax(0, 1fr) auto; } ferrumtix-linux .ftl-pick > :nth-child(4) { grid-column: 2 / -1; } }
      ferrumtix-linux .ftl-unit { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 4px 14px; width: 100%; padding: 7px 0; background: none; border: none; border-bottom: 1px solid var(--border); border-radius: 0; text-align: left; font-size: 0.88rem; overflow-wrap: anywhere; }
      ferrumtix-linux .ftl-unit:hover { background: var(--surface-2); }
      ferrumtix-linux .ftl-unit .ftl-state { min-width: 0; }
      ferrumtix-linux .ftl-facts a.ftl-err { margin-right: 4px; }
      ferrumtix-linux .ftl-sec { flex-wrap: nowrap; }
      ferrumtix-linux .ftl-sec > button { flex: none; }
      ferrumtix-linux .ftl-views { flex: 1; min-width: 0; display: flex; gap: 4px; overflow-x: auto; scrollbar-width: none; }
      ferrumtix-linux .ftl-views a { flex: none; display: inline-flex; align-items: center; gap: 6px; padding: 5px 12px; border-radius: 999px; color: var(--text-dim); text-decoration: none; font-size: 0.88rem; white-space: nowrap; }
      ferrumtix-linux .ftl-views a:hover { color: var(--text); }
      ferrumtix-linux .ftl-views a.on { background: var(--surface-2); color: var(--text); }
      ferrumtix-linux .ftl-count { font-size: 0.75rem; color: var(--text-dim); font-variant-numeric: tabular-nums; }
      ferrumtix-linux .ftl-count.new { color: var(--warn, #d29922); }
      ferrumtix-linux .ftl-note { margin: 0; }
      ferrumtix-linux .ftl-stat { font-variant-numeric: tabular-nums; }
      ferrumtix-linux .ftl-fields.ftl-flush { padding: 0; }
      ferrumtix-linux form.ftl-sub input[type=checkbox] { width: auto; margin: 0; }
      ferrumtix-linux form.ftl-sub input[type=time] { width: 130px; }
      ferrumtix-linux form.ftl-sub fieldset { border: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 10px; min-width: 0; }
      ferrumtix-linux form.ftl-sub legend { font-weight: 600; font-size: 0.9rem; margin-bottom: 6px; padding: 0; }
      ferrumtix-linux .ftl-guest .ftl-cols label.ftl-wide { flex: 3 1 220px; }
      ferrumtix-linux .ftl-short input { width: 110px; }
      ferrumtix-linux .ftl-guest { max-width: 640px; }
      ferrumtix-linux .ftl-guest p { margin: 0; }
      ferrumtix-linux .ftl-guest .ftl-cols { flex-wrap: wrap; align-items: flex-end; }
      ferrumtix-linux .ftl-guest .ftl-cols label { flex: 1 1 150px; min-width: 0; }
      ferrumtix-linux .ftl-days { gap: 8px 18px; margin-top: 6px; }
      ferrumtix-linux .ftl-tile input[type=time] { width: 130px; }
      ferrumtix-linux .ftl-tile select { max-width: 420px; }
      ferrumtix-linux .ftl-tags { margin: 0 0 12px; }
      ferrumtix-linux .ftl-batch { border: 1px solid var(--border); border-radius: 8px; padding: 10px 14px; }
      ferrumtix-linux .ftl-limit { min-width: 230px; }
      ferrumtix-linux form.ftl-form label.ftl-check { margin: 0; color: var(--text); }
      ferrumtix-linux form.ftl-form label.ftl-check input { margin: 0; flex: none; }
      ferrumtix-linux form.ftl-form label.ftl-limits { display: grid; grid-template-columns: 13px minmax(0, 1fr) 84px 4.5em; align-items: center; max-width: 480px; }
      ferrumtix-linux form.ftl-form label.ftl-check.ftl-in { margin-left: 26px; }
      ferrumtix-linux form.ftl-sub fieldset { margin: 8px 0; }
      ferrumtix-linux .ftl-tile input[type=number] { width: 84px; }
      ferrumtix-linux .ftl-actions > .ftl-on { border-color: var(--accent); color: var(--accent); }
      ferrumtix-linux { --ftl-1: #338ced; --ftl-2: #e76624; --ftl-3: #00a888; --ftl-4: #d28e05; }
      :root[data-theme='light'] ferrumtix-linux { --ftl-1: #257de0; --ftl-2: #f47230; --ftl-3: #00b894; --ftl-4: #f2a600; }
      ferrumtix-linux .ftl-charts { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 400px), 1fr)); gap: 22px 28px; }
      ferrumtix-linux .ftl-chart { margin: 0; min-width: 0; }
      ferrumtix-linux .ftl-chart figcaption { display: flex; flex-direction: column; gap: 2px; font-size: 0.85rem; margin-bottom: 8px; }
      ferrumtix-linux .ftl-chart figcaption strong { font-size: 0.95rem; }
      ferrumtix-linux .ftl-key-row { display: flex; align-items: center; gap: 4px 8px; flex-wrap: wrap; }
      ferrumtix-linux .ftl-key-row i, ferrumtix-linux .ftl-tip i { display: inline-block; width: 14px; height: 3px; border-radius: 2px; margin-right: 2px; vertical-align: middle; }
      ferrumtix-linux .ftl-s1 { background: var(--ftl-1); } ferrumtix-linux .ftl-s2 { background: var(--ftl-2); } ferrumtix-linux .ftl-s3 { background: var(--ftl-3); } ferrumtix-linux .ftl-s4 { background: var(--ftl-4); }
      ferrumtix-linux .ftl-plot { display: flex; gap: 8px; }
      ferrumtix-linux .ftl-y { display: flex; flex-direction: column; justify-content: space-between; align-items: flex-end; width: 62px; flex: none; font-size: 0.75rem; color: var(--text-dim); margin: -0.5em 0; white-space: nowrap; }
      ferrumtix-linux .ftl-canvas { position: relative; flex: 1; min-width: 0; height: 150px; touch-action: pan-y; }
      ferrumtix-linux .ftl-canvas svg { display: block; width: 100%; height: 100%; overflow: visible; }
      ferrumtix-linux .ftl-grid { stroke: var(--border); stroke-width: 1; vector-effect: non-scaling-stroke; }
      ferrumtix-linux .ftl-line { fill: none; stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; vector-effect: non-scaling-stroke; }
      ferrumtix-linux .ftl-l1 { stroke: var(--ftl-1); } ferrumtix-linux .ftl-l2 { stroke: var(--ftl-2); } ferrumtix-linux .ftl-l3 { stroke: var(--ftl-3); } ferrumtix-linux .ftl-l4 { stroke: var(--ftl-4); }
      ferrumtix-linux .ftl-cross { position: absolute; top: 0; bottom: 0; width: 1px; background: var(--text-dim); pointer-events: none; }
      ferrumtix-linux .ftl-tip { position: absolute; top: 4px; z-index: 2; background: var(--surface); border: 1px solid var(--border); border-radius: 8px; padding: 6px 10px; font-size: 0.8rem; white-space: nowrap; pointer-events: none; box-shadow: 0 4px 14px rgb(0 0 0 / 0.25); }
      ferrumtix-linux .ftl-x { display: flex; justify-content: space-between; margin: 6px 0 0 70px; font-size: 0.75rem; color: var(--text-dim); }
      ferrumtix-linux [hidden] { display: none !important; }
      ferrumtix-linux .ftl-fields { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 8px 16px; padding: 6px 0 6px 26px; }
      /* Überblick: alle Balken beginnen an derselben Stelle, ob CPU, Speicher oder Platte. */
      @media (min-width: 601px) { ferrumtix-linux .ftl-over .ftl-facts { grid-template-columns: 12rem 1fr; } ferrumtix-linux .ftl-over .ftl-lbl { width: calc(12rem + 8px); } ferrumtix-linux .ftl-over .ftl-row { font-size: inherit; } }
      @media (max-width: 600px) { ferrumtix-linux .ftl-list { grid-template-columns: 1fr; } ferrumtix-linux .ftl-facts { grid-template-columns: 1fr; gap: 2px; } ferrumtix-linux .ftl-facts dd { margin-bottom: 8px; flex-wrap: wrap; } }
    </style>`
  }
}

if (!customElements.get('ferrumtix-linux')) customElements.define('ferrumtix-linux', FerrumTixLinux)
