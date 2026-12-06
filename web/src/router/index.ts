import { createRouter, createWebHistory } from 'vue-router'
import BulkImport from '@/views/BulkImport.vue'
import LibraryList from '@/views/LibraryList.vue'
import SearchPlayground from '@/views/SearchPlayground.vue'
import SectionManager from '@/views/SectionManager.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'library-list', component: LibraryList },
    { path: '/libraries/:id', name: 'section-manager', component: SectionManager },
    { path: '/import', name: 'bulk-import', component: BulkImport },
    { path: '/search', name: 'search-playground', component: SearchPlayground },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

export default router
