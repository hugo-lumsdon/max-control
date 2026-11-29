import { mount } from 'svelte';
import App from './App.svelte';
import '@fontsource-variable/geist/wght.css';
import './style.css';
import './layout.css';
import './theme.css';
mount(App, { target: document.getElementById('app') });
