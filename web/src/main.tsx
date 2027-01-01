// 挂载React应用。React application entry point.

import './styles/index.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app/App'

const root = document.getElementById('root')
if (!root) throw new Error('Missing HomeMemo root element')

createRoot(root).render(<StrictMode><App /></StrictMode>)
