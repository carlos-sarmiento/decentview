import '@astryxdesign/core/reset.css'
import '@astryxdesign/core/astryx.css'
import '@astryxdesign/theme-chocolate/theme.css'

import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { Theme } from '@astryxdesign/core/theme'
import { chocolateTheme } from '@astryxdesign/theme-chocolate/built'
import App from './App'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Theme theme={chocolateTheme} mode="system">
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </Theme>
  </StrictMode>,
)
