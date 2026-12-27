import { useQuery } from '@tanstack/react-query'
import { lazy, Suspense } from 'react'
import { Navigate, Routes, Route } from 'react-router-dom'
import { api } from './api'
import Layout from './components/Layout'
import Login from './pages/Login'
import { Button, FullScreenLoader } from './components/ui'

const Dashboard = lazy(() => import('./pages/Dashboard'))
const Projects = lazy(() => import('./pages/Projects'))
const ProjectDetail = lazy(() => import('./pages/ProjectDetail'))
const StackDetail = lazy(() => import('./pages/StackDetail'))
const Services = lazy(() => import('./pages/Services'))
const ServiceDetail = lazy(() => import('./pages/ServiceDetail'))
const Addons = lazy(() => import('./pages/Addons'))
const AddonDetail = lazy(() => import('./pages/AddonDetail'))
const Alerts = lazy(() => import('./pages/Alerts'))
const Tasks = lazy(() => import('./pages/Tasks'))
const AddPhone = lazy(() => import('./pages/AddPhone'))
const ServerDetail = lazy(() => import('./pages/ServerDetail'))
const Events = lazy(() => import('./pages/Events'))
const Settings = lazy(() => import('./pages/Settings'))

export default function App() {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me, retry: false, staleTime: 30_000 })

  if (me.isLoading) {
    return <FullScreenLoader label="Connecting to phleet" />
  }

  if (me.isError) {
    const status = (me.error as { status?: number }).status
    if (status === 401) return <Login />
    return (
      <div className="grid h-full place-items-center px-6">
        <div className="max-w-sm text-center">
          <div className="text-sm font-medium text-zinc-200">Control plane unreachable</div>
          <p className="mt-2 text-xs leading-relaxed text-zinc-500">
            {String((me.error as Error).message || me.error)}
          </p>
          <Button className="mt-4" onClick={() => me.refetch()}>
            Retry
          </Button>
        </div>
      </div>
    )
  }

  return (
    <Suspense fallback={<FullScreenLoader label="Loading view" />}>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<Dashboard />} />
          <Route path="projects" element={<Projects />} />
          <Route path="projects/:id" element={<ProjectDetail />} />
          <Route path="stacks/:id" element={<StackDetail />} />
          <Route path="services" element={<Services />} />
          <Route path="services/:id" element={<ServiceDetail />} />
          <Route path="addons" element={<Addons />} />
          <Route path="addons/:id" element={<AddonDetail />} />
          {/* Old links: the page was called Data before addons were generalised. */}
          <Route path="data" element={<Navigate to="/addons" replace />} />
          <Route path="data/:id" element={<Navigate to="/addons" replace />} />
          <Route path="alerts" element={<Alerts />} />
          <Route path="tasks" element={<Tasks />} />
          <Route path="servers/add" element={<AddPhone />} />
          <Route path="servers/:id" element={<ServerDetail />} />
          <Route path="events" element={<Events />} />
          <Route path="settings" element={<Settings />} />
          <Route
            path="*"
            element={
              <div className="grid h-full place-items-center text-sm text-zinc-500">Not found</div>
            }
          />
        </Route>
      </Routes>
    </Suspense>
  )
}
