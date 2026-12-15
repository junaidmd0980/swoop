<script lang='ts'>
  import { onMount, onDestroy } from 'svelte'
  import { fade, fly, scale, slide } from 'svelte/transition'
  import {
    GetConfig, GetSettings, SaveSettings, PickSaveFolder, ChooseOutDir,
    StartReceiving, StopReceiving, RespondToOffer,
    FindPeers, Preview, Send, Cancel, PickFiles, PickFolder, OpenFolder,
    GetHistory, ClearHistory, DiagnoseNetwork, AppVersion, OpenURL, CancelIncoming,
  } from '../wailsjs/go/main/App'
  import { EventsOn, OnFileDrop, OnFileDropOff, ClipboardSetText } from '../wailsjs/runtime/runtime'

  type View = 'send' | 'receive' | 'history' | 'settings'
  const TABS: View[] = ['send', 'receive', 'history']
  const REPO = 'https://github.com/junaidmd0980/swoop'

  let view: View = 'send'
  let tabIndex = 0
  let error = ''
  let notice = ''
  let lastLog = ''
  let outDir = ''
  let copied = false
  let copiedVal = ''
  let version = ''

  // receive
  let info: any = null
  let incoming: any = null
  let saved: any = null

  // progress (shared)
  let progress: any = null
  let pct = 0
  let eta = 0

  // send
  let paths: string[] = []
  let preview: any = null
  let peers: any[] = []
  let selected: any = null
  let manual = false
  let mAddr = ''
  let mFp = ''
  let pin = ''
  let sending = false
  let sentOk = false
  let timer: any
  const offs: (() => void)[] = []

  // history
  let history: any[] = []
  let openId = ''

  // settings and help
  let settings: any = null
  let sDevice = ''
  let sDir = ''
  let settingsDirty = false
  let diag: any = null
  let diagBusy = false

  let sentTimer: any
  let savedTimer: any
  let logTimer: any
  let noticeTimer: any

  function showSent() {
    sentOk = true
    clearTimeout(sentTimer)
    sentTimer = setTimeout(() => (sentOk = false), 4000)
  }
  function showSaved(d: any) {
    saved = d
    clearTimeout(savedTimer)
    savedTimer = setTimeout(() => (saved = null), 10000)
  }
  function showLog(m: string) {
    lastLog = m
    clearTimeout(logTimer)
    logTimer = setTimeout(() => (lastLog = ''), 5000)
  }
  function showNotice(m: string) {
    notice = m
    clearTimeout(noticeTimer)
    noticeTimer = setTimeout(() => (notice = ''), 3000)
  }
  function openSaved() {
    OpenFolder(info ? info.outDir : outDir)
    saved = null
    clearTimeout(savedTimer)
  }

  $: tabIndex = TABS.indexOf(view)
  $: pct = progress && progress.total > 0 ? Math.min(100, (progress.done / progress.total) * 100) : 0
  $: eta = progress && progress.phase !== 'hashing' && progress.speed > 0
      ? Math.max(0, Math.round((progress.total - progress.done) / progress.speed)) : 0
  $: settingsDirty = !!settings && (sDevice.trim() !== settings.deviceName || sDir !== settings.outDir)

  function fmt(n: number): string {
    if (!n) return '0 B'
    const u = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
    const i = Math.min(Math.floor(Math.log(n) / Math.log(1024)), u.length - 1)
    return (n / Math.pow(1024, i)).toFixed(i ? 1 : 0) + ' ' + u[i]
  }
  function fmtTime(s: number): string {
    return s < 60 ? s + 's' : Math.floor(s / 60) + 'm ' + (s % 60) + 's'
  }
  function base(p: string): string {
    return p.split(/[\\/]/).pop() || p
  }
  function when(ms: number): string {
    return new Date(ms).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
  }

  // ----- navigation -----
  function pickTab(v: View) {
    if (view === v) return
    view = v
    if (v === 'send') refreshPeers()
    if (v === 'history') loadHistory()
    if (v === 'settings') loadSettings()
  }

  // ----- receive -----
  async function startReceive() {
    error = ''
    saved = null
    try {
      info = await StartReceiving()
    } catch (e) {
      error = String(e)
    }
  }
  async function stopReceive() {
    await StopReceiving()
    info = null
    incoming = null
    progress = null
  }
  function answer(ok: boolean) {
    if (incoming) RespondToOffer(incoming.id, ok)
    incoming = null
  }
  async function changeDir() {
    const d = await ChooseOutDir()
    if (d) outDir = d
  }
  async function copyPin() {
    try {
      await ClipboardSetText(info.pin)
      copied = true
      setTimeout(() => (copied = false), 1500)
    } catch (e) {}
  }
  async function copyText(text: string) {
    try {
      await ClipboardSetText(text)
      copiedVal = text
      setTimeout(() => {
        if (copiedVal === text) copiedVal = ''
      }, 1500)
    } catch (e) {}
  }

  // ----- send -----
  async function refreshPeers() {
    try {
      peers = (await FindPeers()) || []
    } catch (e) {
      peers = []
    }
  }
  async function addPaths(p: string[]) {
    paths = Array.from(new Set([...paths, ...p]))
    if (!paths.length) {
      preview = null
      return
    }
    try {
      preview = await Preview(paths)
      error = ''
    } catch (e) {
      preview = null
      error = String(e)
    }
  }
  async function addFiles() {
    const p = await PickFiles()
    if (p && p.length) addPaths(p)
  }
  async function addFolder() {
    const p = await PickFolder()
    if (p) addPaths([p])
  }
  function removePath(p: string) {
    paths = paths.filter((x) => x !== p)
    addPaths([])
  }
  async function send() {
    error = ''
    sentOk = false
    let ip = ''
    let port = 0
    let fp = ''
    let name = ''
    if (manual) {
      const i = mAddr.lastIndexOf(':')
      ip = mAddr.slice(0, i).trim()
      port = parseInt(mAddr.slice(i + 1), 10)
      fp = mFp
      name = ip
    } else if (selected) {
      ip = selected.ip
      port = selected.port
      fp = selected.fingerprint
      name = selected.name
    }
    if (!ip || !port) {
      error = 'Choose a PC first, or enter its address.'
      return
    }
    sending = true
    try {
      await Send(ip, port, fp, pin, paths, name)
      showSent()
      paths = []
      preview = null
      pin = ''
    } catch (e) {
      error = String(e)
    }
    sending = false
    progress = null
  }

  // ----- history -----
  async function loadHistory() {
    try {
      history = (await GetHistory()) || []
    } catch (e) {
      history = []
    }
  }
  async function clearHistory() {
    await ClearHistory()
    history = []
  }

  // ----- settings, help, about -----
  async function loadSettings() {
    try {
      settings = await GetSettings()
      sDevice = settings.deviceName
      sDir = settings.outDir
    } catch (e) {
      error = String(e)
    }
  }
  async function pickSaveDir() {
    const d = await PickSaveFolder()
    if (d) sDir = d
  }
  async function saveSettings() {
    error = ''
    try {
      settings = await SaveSettings({ deviceName: sDevice, outDir: sDir } as any)
      sDevice = settings.deviceName
      sDir = settings.outDir
      outDir = settings.outDir
      showNotice(info ? 'Saved. The new name applies the next time you start receiving.' : 'Settings saved')
    } catch (e) {
      error = String(e)
    }
  }
  async function runDiag() {
    diagBusy = true
    diag = null
    try {
      diag = await DiagnoseNetwork()
    } catch (e) {
      error = String(e)
    }
    diagBusy = false
  }

  onMount(() => {
    GetConfig().then((c: any) => (outDir = c.outDir))
    AppVersion().then((v: string) => (version = v))
    refreshPeers()

    // Files dropped anywhere on the window. Needs EnableFileDrop and DisableWebViewDrop in main.go.
    OnFileDrop((_x: number, _y: number, p: string[]) => {
      if (sending) return
      pickTab('send')
      addPaths(p)
    }, false)

    offs.push(EventsOn('incoming', (d: any) => (incoming = d)))
    offs.push(EventsOn('incoming-expired', () => (incoming = null)))
    offs.push(EventsOn('progress', (p: any) => (progress = p)))
    offs.push(EventsOn('saved', (d: any) => { showSaved(d); progress = null; lastLog = '' }))
    offs.push(EventsOn('failed', (r: string) => { error = r; progress = null; lastLog = '' }))
    offs.push(EventsOn('log', (m: string) => showLog(m)))
    offs.push(EventsOn('cancelled', () => { progress = null; lastLog = ''; showNotice('Transfer cancelled') }))
    offs.push(EventsOn('history-changed', () => { if (view === 'history') loadHistory() }))
    offs.push(EventsOn('receive-stopped', (r: string) => {
      if (r) error = r
      info = null
      incoming = null
    }))
    timer = setInterval(() => {
      if (view === 'send' && !sending && !manual) refreshPeers()
    }, 6000)
  })
  onDestroy(() => {
    OnFileDropOff()
    offs.forEach((f) => f())
    clearInterval(timer)
    clearTimeout(sentTimer)
    clearTimeout(savedTimer)
    clearTimeout(logTimer)
    clearTimeout(noticeTimer)
  })
</script>

<main class='app'>
  <nav class='tabs' role='tablist' aria-label='Mode'>
    <span class='thumb' style='transform: translateX({Math.max(tabIndex, 0) * 100}%); opacity: {tabIndex < 0 ? 0 : 1}'></span>
    <button role='tab' aria-selected={view === 'send'} class:on={view === 'send'} on:click={() => pickTab('send')}>Send</button>
    <button role='tab' aria-selected={view === 'receive'} class:on={view === 'receive'} on:click={() => pickTab('receive')}>
      Receive
      {#if info}<i class='live' aria-label='Receiving'></i>{/if}
    </button>
    <button role='tab' aria-selected={view === 'history'} class:on={view === 'history'} on:click={() => pickTab('history')}>History</button>
  </nav>

  <button class='gear' class:on={view === 'settings'} aria-label='Settings' title='Settings'
    on:click={() => pickTab(view === 'settings' ? 'send' : 'settings')}>
    <svg viewBox='0 0 24 24' width='18' height='18' fill='none' stroke='currentColor' stroke-width='1.75' stroke-linecap='round' aria-hidden='true'>
      <path d='M4 7h10M18 7h2M4 17h2M10 17h10' />
      <circle cx='16' cy='7' r='2' />
      <circle cx='8' cy='17' r='2' />
    </svg>
  </button>

  {#key view}
    <div class='page' in:fly={{ y: 6, duration: 200 }}>
      {#if view === 'send'}
        <section class='send'>
          <div class='col'>
            <div class='head'>
              <h2>Files</h2>
              {#if preview}
                <span class='muted'>{preview.count} {preview.count === 1 ? 'file' : 'files'}, {fmt(preview.total)}</span>
              {/if}
            </div>

            <div class='drop'>
              <div class='drop-icon' aria-hidden='true'>
                <svg viewBox='0 0 24 24' width='18' height='18' fill='none' stroke='currentColor' stroke-width='1.75' stroke-linecap='round' stroke-linejoin='round'>
                  <path d='M12 16V4M7 9l5-5 5 5M4 20h16' />
                </svg>
              </div>
              <strong>Drop files or folders here</strong>
              <div class='row'>
                <button class='btn sm' on:click={addFiles}>Add files</button>
                <button class='btn sm' on:click={addFolder}>Add folder</button>
              </div>
            </div>

            {#if paths.length}
              <ul class='list files'>
                {#each paths as p (p)}
                  <li in:fly={{ y: -4, duration: 160 }}>
                    <span class='fname'><b>{base(p)}</b><small>{p}</small></span>
                    <button class='icon' on:click={() => removePath(p)} aria-label='Remove {base(p)}' title='Remove'>
                      <svg viewBox='0 0 16 16' width='14' height='14' fill='none' stroke='currentColor' stroke-width='1.75' stroke-linecap='round' aria-hidden='true'>
                        <path d='M4 4l8 8M12 4l-8 8' />
                      </svg>
                    </button>
                  </li>
                {/each}
              </ul>
            {/if}
          </div>

          <div class='col'>
            <div class='head'>
              <h2>Send to</h2>
              <button class='text sm' on:click={() => (manual = !manual)}>
                {manual ? 'Nearby PCs' : 'Enter address'}
              </button>
            </div>

            {#if !manual}
              <div class='list peers'>
                {#each peers as p}
                  <button
                    class='row-btn peer'
                    class:on={selected && selected.ip === p.ip && selected.port === p.port}
                    aria-pressed={!!(selected && selected.ip === p.ip && selected.port === p.port)}
                    on:click={() => (selected = p)}
                    in:fly={{ y: -4, duration: 160 }}
                  >
                    <span class='avatar'>{p.name.slice(0, 1).toUpperCase()}</span>
                    <span class='pname'><b>{p.name}</b><small>{p.ip}</small></span>
                    <span class='radio'></span>
                  </button>
                {:else}
                  <div class='empty'>
                    <span class='spin'></span>
                    <span>Looking for PCs in Receive mode</span>
                  </div>
                {/each}
              </div>
              <button class='text sm refresh' on:click={refreshPeers}>Refresh</button>
            {:else}
              <label class='field'>
                <span>Address and port</span>
                <input placeholder='192.168.1.25:8443' bind:value={mAddr} />
              </label>
              <label class='field'>
                <span>Fingerprint</span>
                <input placeholder='64 characters shown on the receiver' bind:value={mFp} />
              </label>
            {/if}

            <label class='field pin-field' for='pin'>
              <span>PIN shown on the other PC</span>
            </label>
            <div class='sendbar'>
              <input
                id='pin'
                class='pinbox'
                inputmode='numeric'
                maxlength='6'
                placeholder='000000'
                bind:value={pin}
                on:input={() => (pin = pin.replace(/\D/g, '').slice(0, 6))}
              />
              <button
                class='primary grow'
                on:click={send}
                disabled={sending || !paths.length || pin.length < 6 || (!manual && !selected) || (manual && (!mAddr || !mFp))}
              >
                {sending ? 'Sending' : 'Send'}
              </button>
            </div>
          </div>
        </section>

      {:else if view === 'receive'}
        <section class='receive'>
          {#if !info}
            <div class='idle'>
              <h2 class='big'>Receive files</h2>
              <p class='muted'>Start receiving to get a PIN. The sender enters it to connect.</p>
              <button class='primary' on:click={startReceive}>Start receiving</button>
              <p class='muted small'>
                Saved to
                <button class='text' on:click={changeDir} title='Change folder'>{outDir}</button>
              </p>
            </div>
          {:else}
            <div class='active'>
              <p class='muted'>Enter this PIN on the sending PC</p>
              <div class='pin' aria-label='PIN {info.pin}'>{info.pin}</div>
              <button class='btn' on:click={copyPin}>{copied ? 'Copied' : 'Copy PIN'}</button>

              <div class='status'>
                <span class='dot' class:busy={!!progress}></span>
                <strong>{progress ? 'Receiving files' : 'Waiting for a sender'}</strong>
              </div>

              <dl class='meta'>
                <div><dt>This PC</dt><dd>{info.name}</dd></div>
                <div>
                  <dt>Saving to</dt>
                  <dd><button class='text' on:click={() => OpenFolder(info.outDir)}>{info.outDir}</button></dd>
                </div>
              </dl>

              {#if lastLog && !progress}<p class='log' transition:fade={{ duration: 120 }}>{lastLog}</p>{/if}

              <details class='advanced'>
                <summary>Connect by address instead</summary>
                <div class='adv-body'>
                  <p>If the sender can't find this PC, enter one of these addresses:</p>
                  <div class='chips'>
                    {#each info.addresses as a}
                      <button class='chip' on:click={() => copyText(a)} title='Copy'>
                        <code>{a}</code><span>{copiedVal === a ? 'Copied' : 'Copy'}</span>
                      </button>
                    {/each}
                  </div>
                  <p>and this fingerprint:</p>
                  <button class='chip' on:click={() => copyText(info.fingerprint)} title='Copy'>
                    <code>{info.fingerprint}</code><span>{copiedVal === info.fingerprint ? 'Copied' : 'Copy'}</span>
                  </button>
                </div>
              </details>

              <button class='btn stop' on:click={stopReceive} disabled={!!progress}>Stop receiving</button>
            </div>
          {/if}
        </section>

      {:else if view === 'history'}
        <section class='history'>
          <div class='head'>
            <h2>Recent transfers</h2>
            {#if history.length}<button class='text sm' on:click={clearHistory}>Clear history</button>{/if}
          </div>

          {#if history.length}
            <ul class='list hist'>
              {#each history as h (h.id)}
                <li>
                  <button class='hrow' aria-expanded={openId === h.id} on:click={() => (openId = openId === h.id ? '' : h.id)}>
                    <span class='dir' class:in={h.direction === 'received'} aria-hidden='true'>
                      {#if h.direction === 'sent'}
                        <svg viewBox='0 0 24 24' width='15' height='15' fill='none' stroke='currentColor' stroke-width='1.9' stroke-linecap='round' stroke-linejoin='round'><path d='M7 17L17 7M17 7H8M17 7V16' /></svg>
                      {:else}
                        <svg viewBox='0 0 24 24' width='15' height='15' fill='none' stroke='currentColor' stroke-width='1.9' stroke-linecap='round' stroke-linejoin='round'><path d='M17 7L7 17M7 17H16M7 17V8' /></svg>
                      {/if}
                    </span>
                    <span class='hmain'>
                      <b>{h.direction === 'sent' ? 'Sent to' : 'Received from'} {h.peer || 'unknown PC'}</b>
                      <small class:err={!h.ok}>{h.ok ? h.names : 'Failed: ' + (h.error || 'unknown error')}</small>
                    </span>
                    <span class='hside'>
                      <span class='mono'>{h.files} {h.files === 1 ? 'file' : 'files'}, {fmt(h.bytes)}</span>
                      <small>{when(h.time)}</small>
                    </span>
                    <svg class='chev' class:open={openId === h.id} viewBox='0 0 16 16' width='14' height='14' fill='none' stroke='currentColor' stroke-width='1.8' stroke-linecap='round' stroke-linejoin='round' aria-hidden='true'><path d='M4 6l4 4 4-4' /></svg>
                  </button>

                  {#if openId === h.id}
                    <div class='hdetail' transition:slide={{ duration: 180 }}>
                      <dl>
                        <div><dt>Device</dt><dd>{h.peer || 'Unknown'}</dd></div>
                        <div><dt>IP address</dt><dd class='mono'>{h.addr || 'Not recorded'}</dd></div>
                        <div><dt>Direction</dt><dd>{h.direction === 'sent' ? 'Sent from this PC' : 'Received on this PC'}</dd></div>
                        <div><dt>Time</dt><dd>{new Date(h.time).toLocaleString()}</dd></div>
                        <div><dt>Size</dt><dd>{h.files} {h.files === 1 ? 'file' : 'files'}, {fmt(h.bytes)}</dd></div>
                        <div><dt>Result</dt><dd class:err={!h.ok}>{h.ok ? 'Completed' : 'Failed: ' + (h.error || 'unknown error')}</dd></div>
                      </dl>
                      {#if h.list && h.list.length}
                        <p class='lhead'>Items</p>
                        <ul class='ilist'>{#each h.list as n}<li>{n}</li>{/each}</ul>
                      {/if}
                      {#if h.direction === 'received' && h.ok && h.folder}
                        <button class='btn sm' on:click={() => OpenFolder(h.folder)}>Open folder</button>
                      {/if}
                    </div>
                  {/if}
                </li>
              {/each}
            </ul>
          {:else}
            <div class='blank'>
              <strong>No transfers yet</strong>
              <p class='muted'>Files you send or receive will appear here.</p>
            </div>
          {/if}
        </section>

      {:else}
        <section class='settings'>
          <h2 class='big'>Settings</h2>

          <div class='group'>
            <label class='field' for='dev'><span>Device name</span></label>
            <input id='dev' bind:value={sDevice} maxlength='40' placeholder='My laptop' />
            <p class='muted small'>Other PCs see this name when you send or receive.</p>

            <label class='field' for='dir'><span>Save received files to</span></label>
            <div class='sendbar'>
              <input id='dir' class='grow' bind:value={sDir} readonly />
              <button class='btn' on:click={pickSaveDir}>Change</button>
            </div>

            <div class='row end'>
              <button class='primary' on:click={saveSettings} disabled={!settingsDirty}>Save changes</button>
            </div>
          </div>

          <div class='group'>
            <h3>Can't find another PC?</h3>
            <ul class='hints'>
              <li>On the other PC, open Swoop and start receiving.</li>
              <li>Both PCs must be on the same Wi-Fi or network, set to Private in Windows.</li>
              <li>Allow Swoop through Windows Firewall on both PCs.</li>
              <li>Guest and public Wi-Fi often blocks PCs from talking to each other. A phone hotspot works.</li>
            </ul>
            <button class='btn' on:click={runDiag} disabled={diagBusy}>{diagBusy ? 'Checking...' : 'Test network'}</button>

            {#if diag}
              <div class='diag' in:fade={{ duration: 150 }}>
                <p><b>This PC</b></p>
                {#each diag.adapters || [] as a}<div><code>{a}</code></div>{:else}<p class='muted'>No active network adapter.</p>{/each}
                <p><b>{(diag.peers || []).length} {(diag.peers || []).length === 1 ? 'PC' : 'PCs'} found</b></p>
                {#each diag.peers || [] as p}<div class='muted'>{p.name}, {p.ip}</div>{/each}
                {#if (diag.hints || []).length}
                  <ul class='hints'>{#each diag.hints as h}<li>{h}</li>{/each}</ul>
                {/if}
              </div>
            {/if}
          </div>

          <div class='group about'>
            <h3>About</h3>
            <p class='muted'>Swoop {version}. Direct, encrypted file transfer between PCs on the same network. Open source under the MIT license.</p>
            <button class='text' on:click={() => OpenURL(REPO)}>View on GitHub</button>
          </div>
        </section>
      {/if}
    </div>
  {/key}

  {#if progress}
    <section class='progress' aria-live='polite' in:fly={{ y: 8, duration: 200 }} out:fade={{ duration: 120 }}>
      <div class='phead'>
        <div class='ptitle'>
          <strong>{progress.phase === 'hashing' ? 'Preparing files' : progress.phase === 'receiving' ? 'Receiving' : 'Sending'}</strong>
          <span class='muted'>File {progress.index} of {progress.count}</span>
        </div>
        {#if progress.phase !== 'hashing'}<span class='pct'>{pct.toFixed(0)}%</span>{/if}
      </div>

      <div class='bar'>
        {#if progress.phase === 'hashing'}
          <i class='indet'></i>
        {:else}
          <i class='fill' style='width: {pct}%'></i>
        {/if}
      </div>

      <div class='pmeta'>
        <span class='ellipsis'>{base(progress.file)}</span>
        {#if progress.phase !== 'hashing'}
          <span class='mono'>
            {fmt(progress.done)} of {fmt(progress.total)}, {fmt(progress.speed)}/s{eta ? ', ' + fmtTime(eta) + ' left' : ''}
          </span>
        {/if}
      </div>

      {#if sending}
        <div class='pactions'><button class='btn sm' on:click={() => Cancel()}>Cancel</button></div>
      {:else if info && progress.phase === 'receiving'}
        <div class='pactions'><button class='btn sm' on:click={() => CancelIncoming()}>Cancel transfer</button></div>
      {/if}
    </section>
  {/if}
</main>

<div class='toasts' aria-live='polite'>
  {#if error}
    <div class='toast bad' role='alert' transition:fly={{ y: 14, duration: 180 }}>
      <span>{error}</span>
      <button class='text' on:click={() => (error = '')}>Dismiss</button>
    </div>
  {/if}
  {#if notice}
    <div class='toast ok' transition:fly={{ y: 14, duration: 180 }}><span>{notice}</span></div>
  {/if}
  {#if sentOk}
    <div class='toast ok' transition:fly={{ y: 14, duration: 180 }}>
      <span>Sent. The other PC has your files.</span>
    </div>
  {/if}
  {#if saved}
    <div class='toast ok' transition:fly={{ y: 14, duration: 180 }}>
      <span>Received <b>{saved.names}</b> ({fmt(saved.total)})</span>
      <button class='text' on:click={openSaved}>Open folder</button>
    </div>
  {/if}
</div>

{#if incoming}
  <div class='overlay' role='dialog' aria-modal='true' aria-label='Incoming transfer' transition:fade={{ duration: 140 }}>
    <div class='sheet' in:scale={{ start: 0.96, duration: 180 }}>
      <div class='sender'>
        <span class='avatar lg'>{incoming.name.slice(0, 1).toUpperCase()}</span>
        <div class='who'>
          <strong>{incoming.name}</strong>
          <small>{incoming.from}</small>
        </div>
      </div>

      <p class='sum'>
        wants to send you {incoming.count} {incoming.count === 1 ? 'file' : 'files'} ({fmt(incoming.total)})
      </p>

      <ul class='list files tight'>
        {#each incoming.files.slice(0, 8) as f}
          <li><span class='fname'><b>{f.path}</b></span><small>{fmt(f.size)}</small></li>
        {/each}
      </ul>
      {#if incoming.count > 8}<p class='sum'>and {incoming.count - 8} more</p>{/if}

      <div class='row end'>
        <button class='btn' on:click={() => answer(false)}>Decline</button>
        <button class='primary' on:click={() => answer(true)}>Accept</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .app { position: relative; width: 100%; max-width: 860px; margin: 0 auto; padding: 22px 24px 96px; }

  h2 { font-size: 14px; font-weight: 600; margin: 0; }
  h2.big { font-size: 22px; letter-spacing: -0.02em; margin-bottom: 6px; }
  h3 { font-size: 14px; font-weight: 600; margin: 0 0 8px; }
  .muted { color: var(--ink-muted); }
  .small { font-size: 12.5px; }
  .mono { font-family: var(--font-mono); font-size: 12px; font-variant-numeric: tabular-nums; }
  .ellipsis { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }

  /* ---------- buttons ---------- */
  button { cursor: pointer; border: 0; background: none; padding: 0; }
  button:disabled { opacity: 0.45; cursor: not-allowed; }

  .btn, .primary {
    display: inline-flex; align-items: center; justify-content: center; gap: 6px;
    padding: 7px 14px; border-radius: 8px; font-weight: 500;
    transition: background-color 0.15s var(--ease), border-color 0.15s var(--ease), transform 0.1s var(--ease);
  }
  .btn { border: 1px solid var(--border); background: var(--surface); box-shadow: var(--shadow-sm); }
  .btn:hover:not(:disabled) { background: var(--surface-subtle); border-color: var(--border-strong); }
  .primary { background: var(--accent); color: var(--accent-fg); }
  .primary:hover:not(:disabled) { background: var(--accent-hover); }
  .btn:active:not(:disabled), .primary:active:not(:disabled) { transform: scale(0.98); }
  .sm { padding: 5px 11px; font-size: 13px; }
  .grow { flex: 1; min-width: 0; }

  .text { color: var(--accent); font-weight: 500; text-align: left; word-break: break-all; }
  .text:hover { text-decoration: underline; text-underline-offset: 3px; }
  .text.sm { font-size: 13px; }

  .icon { width: 26px; height: 26px; display: grid; place-items: center; color: var(--ink-muted); border-radius: 6px; flex: none; transition: background-color 0.15s var(--ease); }
  .icon:hover { background: var(--surface-hover); color: var(--ink); }

  /* ---------- tabs ---------- */
  .tabs { position: relative; display: grid; grid-template-columns: repeat(3, 1fr); width: 330px; margin: 0 auto 28px; padding: 3px; background: var(--surface-subtle); border: 1px solid var(--border); border-radius: 10px; }
  .thumb { position: absolute; top: 3px; bottom: 3px; left: 3px; width: calc((100% - 6px) / 3); background: var(--surface); border: 1px solid var(--border); border-radius: 7px; box-shadow: var(--shadow-sm); transition: transform 0.26s var(--ease), opacity 0.2s; }
  .tabs button { position: relative; z-index: 1; display: flex; align-items: center; justify-content: center; gap: 7px; padding: 6px 0; font-weight: 500; color: var(--ink-muted); transition: color 0.15s; }
  .tabs button.on { color: var(--ink); }
  .live { width: 6px; height: 6px; border-radius: 50%; background: var(--ok); }

  .gear { position: absolute; top: 22px; right: 24px; width: 34px; height: 34px; display: grid; place-items: center; border-radius: 9px; color: var(--ink-muted); transition: background-color 0.15s var(--ease), color 0.15s; }
  .gear:hover { background: var(--surface-hover); color: var(--ink); }
  .gear.on { background: var(--surface); color: var(--ink); border: 1px solid var(--border); }

  /* ---------- shared ---------- */
  .head { display: flex; align-items: baseline; justify-content: space-between; margin-bottom: 10px; min-height: 22px; }
  .row { display: flex; gap: 8px; }
  .row.end { justify-content: flex-end; margin-top: 20px; }

  .list { list-style: none; margin: 0; padding: 0; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; overflow: hidden; }
  .list > li, .list > .row-btn { border-bottom: 1px solid var(--border); }
  .list > :last-child { border-bottom: 0; }

  .avatar { width: 30px; height: 30px; flex: none; border-radius: 8px; background: var(--surface-subtle); border: 1px solid var(--border); display: grid; place-items: center; font-weight: 600; font-size: 13px; transition: background-color 0.15s var(--ease); }

  .field { display: flex; flex-direction: column; gap: 6px; margin: 12px 0; font-size: 13px; font-weight: 500; }
  input { background: var(--surface); border: 1px solid var(--border); border-radius: 8px; padding: 8px 12px; font-weight: 400; transition: border-color 0.15s var(--ease), box-shadow 0.15s var(--ease); }
  input:focus { border-color: var(--accent); outline: none; box-shadow: 0 0 0 3px var(--accent-soft); }
  input[readonly] { color: var(--ink-muted); }

  /* ---------- send ---------- */
  .send { display: grid; grid-template-columns: 1.1fr 1fr; gap: 28px; }
  .drop { display: flex; flex-direction: column; align-items: center; gap: 6px; text-align: center; padding: 26px 20px; background: var(--surface); border: 1px dashed var(--border-strong); border-radius: 12px; }
  .drop strong { font-weight: 500; }
  .drop .row { margin-top: 8px; }
  .drop-icon { width: 34px; height: 34px; border-radius: 9px; background: var(--surface-subtle); display: grid; place-items: center; color: var(--ink-muted); margin-bottom: 2px; }

  .files { margin-top: 12px; }
  .files li { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 8px 8px 8px 12px; }
  .files.tight li { padding: 7px 12px; }
  .fname { display: flex; flex-direction: column; min-width: 0; }
  .fname b { font-weight: 500; font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .fname small, .files small { color: var(--ink-muted); font-size: 11.5px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .peers { margin-bottom: 8px; }
  .row-btn { display: flex; align-items: center; gap: 12px; width: 100%; padding: 10px 12px; text-align: left; transition: background-color 0.15s var(--ease); }
  .row-btn:hover { background: var(--surface-subtle); }
  .peer.on { background: var(--accent-soft); }
  .peer.on .avatar { background: var(--accent); color: var(--accent-fg); border-color: var(--accent); }
  .pname { display: flex; flex-direction: column; flex: 1; min-width: 0; }
  .pname b { font-weight: 500; font-size: 13px; }
  .pname small { color: var(--ink-muted); font-family: var(--font-mono); font-size: 11px; }
  .radio { width: 16px; height: 16px; flex: none; border-radius: 50%; border: 1.5px solid var(--border-strong); transition: border 0.15s var(--ease); }
  .peer.on .radio { border: 5px solid var(--accent); }
  .refresh { display: inline-block; }

  .empty { display: flex; align-items: center; gap: 10px; padding: 14px 12px; color: var(--ink-muted); font-size: 13px; }
  .spin { flex: none; width: 14px; height: 14px; border-radius: 50%; border: 1.5px solid var(--border-strong); border-top-color: var(--accent); animation: spin 0.8s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }

  .pin-field { margin: 18px 0 6px; }
  .sendbar { display: flex; gap: 8px; }
  .pinbox { width: 128px; font-family: var(--font-mono); font-size: 16px; font-weight: 600; letter-spacing: 0.28em; text-align: center; }
  .sendbar .primary { padding: 9px 16px; }

  /* ---------- receive ---------- */
  .receive { display: flex; justify-content: center; }
  .idle, .active { width: 100%; max-width: 420px; display: flex; flex-direction: column; align-items: center; text-align: center; gap: 12px; padding-top: 12px; }
  .idle p { margin: 0; }
  .pin { font: 600 46px/1 var(--font-mono); letter-spacing: 0.2em; padding-left: 0.2em; font-variant-numeric: tabular-nums; user-select: all; margin: 2px 0 6px; }
  .status { display: flex; align-items: center; gap: 9px; margin-top: 14px; }
  .dot { position: relative; width: 8px; height: 8px; border-radius: 50%; background: var(--ok); }
  .dot::after { content: ''; position: absolute; inset: 0; border-radius: 50%; background: var(--ok); animation: ping 2.2s var(--ease) infinite; }
  .dot.busy::after { animation: none; }
  @keyframes ping { 0% { transform: scale(1); opacity: 0.5; } 75%, 100% { transform: scale(3); opacity: 0; } }

  .meta { width: 100%; margin: 4px 0 0; padding: 14px 16px; text-align: left; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; display: flex; flex-direction: column; gap: 10px; }
  .meta div { display: flex; justify-content: space-between; gap: 16px; align-items: baseline; }
  .meta dt { color: var(--ink-muted); font-size: 12.5px; flex: none; }
  .meta dd { margin: 0; font-weight: 500; font-size: 13px; text-align: right; min-width: 0; }
  .log { margin: 0; font-size: 12px; color: var(--ink-muted); font-family: var(--font-mono); }

  .advanced { width: 100%; text-align: left; font-size: 13px; color: var(--ink-muted); }
  .advanced summary { cursor: pointer; font-weight: 500; color: var(--ink); text-align: center; list-style: none; }
  .advanced summary::-webkit-details-marker { display: none; }
  .advanced summary:hover { text-decoration: underline; text-underline-offset: 3px; }
  .adv-body { margin-top: 10px; padding: 12px 14px; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; }
  .adv-body p { margin: 6px 0; }
  .chips { display: flex; flex-direction: column; gap: 6px; margin-bottom: 8px; }
  .chip { display: flex; justify-content: space-between; align-items: center; gap: 12px; width: 100%; padding: 6px 10px; text-align: left; background: var(--surface-subtle); border: 1px solid var(--border); border-radius: 8px; color: var(--ink-muted); font-size: 12px; transition: border-color 0.15s var(--ease); }
  .chip:hover { border-color: var(--border-strong); color: var(--ink); }
  code { font-family: var(--font-mono); font-size: 12px; color: var(--ink); word-break: break-all; }
  .stop { margin-top: 6px; }

  /* ---------- history ---------- */
  .history { max-width: 640px; margin: 0 auto; }
  .hist > li { display: block; padding: 0; }
  .dir { width: 30px; height: 30px; flex: none; border-radius: 8px; display: grid; place-items: center; background: var(--surface-subtle); color: var(--ink-muted); }
  .dir.in { background: var(--accent-soft); color: var(--accent); }
  .hmain { display: flex; flex-direction: column; flex: 1; min-width: 0; }
  .hmain b { font-weight: 500; font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .hmain small { color: var(--ink-muted); font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .hmain small.err { color: var(--bad); }
  .hside { display: flex; flex-direction: column; align-items: flex-end; flex: none; }
  .hside small { color: var(--ink-muted); font-size: 11.5px; }
  .blank { text-align: center; padding: 56px 0; }
  .hrow { display: flex; align-items: center; gap: 12px; width: 100%; padding: 10px 12px; text-align: left; transition: background-color 0.15s var(--ease); }
  .hrow:hover { background: var(--surface-subtle); }
  .chev { flex: none; color: var(--ink-muted); transition: transform 0.2s var(--ease); }
  .chev.open { transform: rotate(180deg); }
  .hdetail { padding: 6px 16px 14px 54px; background: var(--surface-subtle); border-top: 1px solid var(--border); }
  .hdetail dl { margin: 8px 0; display: flex; flex-direction: column; gap: 6px; }
  .hdetail dl div { display: flex; justify-content: space-between; gap: 16px; align-items: baseline; }
  .hdetail dt { color: var(--ink-muted); font-size: 12.5px; flex: none; }
  .hdetail dd { margin: 0; font-size: 13px; font-weight: 500; text-align: right; min-width: 0; word-break: break-word; }
  .hdetail dd.err { color: var(--bad); }
  .lhead { margin: 10px 0 4px; color: var(--ink-muted); font-size: 12.5px; }
  .ilist { list-style: none; margin: 0 0 10px; padding: 0; max-height: 120px; overflow: auto; font-size: 12.5px; }
  .ilist li { padding: 2px 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .blank p { margin: 4px 0 0; }

  /* ---------- settings ---------- */
  .settings { max-width: 520px; margin: 0 auto; }
  .group { margin-top: 28px; padding-top: 22px; border-top: 1px solid var(--border); }
  .group:first-of-type { margin-top: 18px; padding-top: 0; border-top: 0; }
  .group .field { margin: 14px 0 6px; }
  .group p { margin: 6px 0 12px; }
  .hints { margin: 6px 0 14px; padding-left: 18px; color: var(--ink-muted); }
  .hints li { margin: 3px 0; }
  .diag { margin-top: 14px; padding: 12px 14px; background: var(--surface); border: 1px solid var(--border); border-radius: 10px; }
  .diag p { margin: 8px 0 4px; }
  .diag p:first-child { margin-top: 0; }
  .about .text { display: inline-block; }

  /* ---------- progress ---------- */
  .progress { margin-top: 28px; padding: 16px 18px; background: var(--surface); border: 1px solid var(--border); border-radius: 12px; box-shadow: var(--shadow-sm); }
  .phead { display: flex; justify-content: space-between; align-items: baseline; margin-bottom: 10px; }
  .ptitle { display: flex; align-items: baseline; gap: 8px; }
  .ptitle strong { font-weight: 600; }
  .pct { font-family: var(--font-mono); font-weight: 600; font-variant-numeric: tabular-nums; }
  .bar { height: 6px; background: var(--surface-subtle); border-radius: 99px; overflow: hidden; }
  .fill { display: block; height: 100%; background: var(--accent); border-radius: 99px; transition: width 0.18s linear; }
  .indet { display: block; height: 100%; width: 32%; background: var(--accent); border-radius: 99px; animation: slide 1.2s var(--ease) infinite; }
  @keyframes slide { from { transform: translateX(-100%); } to { transform: translateX(320%); } }
  .pmeta { display: flex; justify-content: space-between; flex-wrap: wrap; gap: 4px 16px; margin-top: 10px; font-size: 12.5px; color: var(--ink-muted); }
  .pactions { display: flex; justify-content: flex-end; margin-top: 12px; padding-top: 12px; border-top: 1px solid var(--border); }

  /* ---------- toasts ---------- */
  .toasts { position: fixed; left: 50%; bottom: 20px; transform: translateX(-50%); width: min(460px, calc(100% - 32px)); display: flex; flex-direction: column; gap: 8px; z-index: 20; pointer-events: none; }
  .toast { pointer-events: auto; display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 10px 14px; border-radius: 10px; border: 1px solid; font-size: 13px; box-shadow: var(--shadow-lg); background: var(--surface); }
  .toast.ok { border-color: var(--ok-border); background: var(--ok-bg); color: var(--ok); }
  .toast.bad { border-color: var(--bad-border); background: var(--bad-bg); color: var(--bad); }
  .toast .text { color: inherit; flex: none; }

  /* ---------- incoming dialog ---------- */
  .overlay { position: fixed; inset: 0; background: rgba(0, 0, 0, 0.42); display: grid; place-items: center; z-index: 30; padding: 16px; }
  .sheet { width: 420px; max-width: 100%; background: var(--surface); border: 1px solid var(--border); border-radius: 14px; padding: 22px; box-shadow: var(--shadow-lg); }
  .sender { display: flex; align-items: center; gap: 12px; }
  .avatar.lg { width: 44px; height: 44px; border-radius: 11px; font-size: 17px; background: var(--accent); color: var(--accent-fg); border-color: var(--accent); }
  .who { display: flex; flex-direction: column; min-width: 0; }
  .who strong { font-size: 18px; font-weight: 600; letter-spacing: -0.01em; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .who small { color: var(--ink-muted); font-family: var(--font-mono); font-size: 12px; }
  .sum { color: var(--ink-muted); margin: 12px 0 0; }
  .sheet .files { max-height: 188px; overflow: auto; }

  @media (max-width: 700px) {
    .send { grid-template-columns: 1fr; }
  }
</style>
