import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import './index.css'
import { AuthError } from './api/client'
import { App } from './App'

let authInvalidating = false

function handleGlobalAuthError(error: unknown) {
  if (!(error instanceof AuthError) || authInvalidating) return
  authInvalidating = true
  queryClient.setQueryData(['auth-me'], null)
  void queryClient.invalidateQueries({ queryKey: ['auth-me'] }).finally(() => {
    authInvalidating = false
  })
}

const queryClient = new QueryClient({
  queryCache: new QueryCache({
    onError: (error, query) => {
      if (query.queryKey[0] === 'auth-me') return
      handleGlobalAuthError(error)
    },
  }),
  mutationCache: new MutationCache({
    onError: (error) => {
      handleGlobalAuthError(error)
    },
  }),
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      gcTime: 10 * 60_000,
      refetchOnWindowFocus: false,
      retry: (failureCount, error) => !(error instanceof AuthError) && failureCount < 1,
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
)

if (import.meta.env.PROD && typeof window !== 'undefined' && 'serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    void navigator.serviceWorker.register('/sw.js').catch(() => {
      // Service Worker requires HTTPS or localhost; ignore gracefully on plain HTTP LAN preview
    })
  })
}
