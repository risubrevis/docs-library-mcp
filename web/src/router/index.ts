import { createRouter, createWebHistory } from 'vue-router'
import BulkImport from '@/views/BulkImport.vue'
import HomeView from '@/views/HomeView.vue'
import SearchView from '@/views/SearchView.vue'
import SectionManager from '@/views/SectionManager.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: HomeView, meta: { title: 'Home' } },
    {
      path: '/libraries/:id',
      name: 'section-manager',
      component: SectionManager,
      meta: { title: 'Section manager' },
    },
    { path: '/import', name: 'bulk-import', component: BulkImport, meta: { title: 'Bulk import' } },
    { path: '/search', name: 'search', component: SearchView, meta: { title: 'Search' } },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

// Redirect aliases resolve onto their target, so they never carry a meta
// title and fall back to the bare app name here.
const APP_NAME = 'Docs Library'

router.afterEach((to) => {
  const title = to.meta.title
  document.title =
    typeof title === 'string' && title !== ''
      ? `${title} · ${APP_NAME}`
      : APP_NAME
})

export default router
