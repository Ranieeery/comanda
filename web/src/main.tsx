import '@fontsource-variable/hanken-grotesk/wght.css'
import './styles.css'

import { QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { forgetUser, queryClient } from './api/queries'
import { App } from './App'
import { restoreHidden } from './lib/hidden'
import { watchInstall } from './offline/install'
import { keepData, restoreData } from './offline/saved'
import { registerServiceWorker } from './offline/update'

restoreHidden()
restoreData(queryClient)
keepData(queryClient, forgetUser)
registerServiceWorker()
watchInstall()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
)
