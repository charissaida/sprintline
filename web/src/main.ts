import { mount } from 'svelte'
import App from './App.svelte'
import './app.css'
import { startLang } from './lib/i18n.svelte'

startLang().then(() => mount(App, { target: document.getElementById('app')! }))
