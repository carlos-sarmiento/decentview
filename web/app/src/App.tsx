import { Routes, Route, useNavigate, useLocation } from 'react-router-dom'
import { AppShell } from '@astryxdesign/core/AppShell'
import { SideNav, SideNavItem, SideNavHeading, SideNavSection } from '@astryxdesign/core/SideNav'
import Dashboard from './views/Dashboard'
import ShotList from './views/ShotList'
import ShotDetailView from './views/ShotDetail'
import Compare from './views/Compare'
import ImportView from './views/Import'
import { CompareProvider } from './compare'

export default function App() {
  const navigate = useNavigate()
  const { pathname } = useLocation()
  const at = (p: string) => (p === '/' ? pathname === '/' : pathname.startsWith(p))
  const item = (label: string, path: string) => (
    <SideNavItem
      label={label}
      isSelected={at(path)}
      onClick={() => navigate(path)}
    />
  )

  return (
    <CompareProvider>
      <AppShell
        sideNav={
          <SideNav header={<SideNavHeading heading="Decent Shots" headingHref="/" />}>
            <SideNavSection title="Espresso">
              {item('Dashboard', '/')}
              {item('Shots', '/shots')}
              {item('Compare', '/compare')}
              {item('Import', '/import')}
            </SideNavSection>
          </SideNav>
        }>
        <div style={{ maxWidth: 1240, margin: '0 auto', padding: '8px 8px 48px' }}>
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/shots" element={<ShotList />} />
            <Route path="/shots/:id" element={<ShotDetailView />} />
            <Route path="/compare" element={<Compare />} />
            <Route path="/import" element={<ImportView />} />
          </Routes>
        </div>
      </AppShell>
    </CompareProvider>
  )
}
