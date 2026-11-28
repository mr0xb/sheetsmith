import './app.css'
import { mount } from 'svelte'
import App from './App.svelte'
import { app } from './lib/state.svelte'

// Load settings first so the saved theme applies from the first frame.
await app.loadPrefs()

export default mount(App, { target: document.getElementById('app')! })
