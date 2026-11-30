import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import { debugLog } from './lib/debuglog.svelte'
import { app } from './lib/state.svelte'

// First, so the Debug Console sees everything from startup on.
debugLog.installConsoleHooks()

// Load the themes and settings first so the saved theme applies from the
// first frame.
await Promise.all([app.loadThemes(), app.loadPrefs()])

export default mount(App, { target: document.getElementById('app')! })
