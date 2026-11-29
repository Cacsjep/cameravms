<script setup lang="ts">
import { api } from '../api'
import { go } from '../router'
import { allTiles, refresh, store, fail } from '../store'
import Icon from '../components/Icon.vue'
import ConfigTabs from '../components/ConfigTabs.vue'

const admin = store.role === 'admin'

function names(ids: string[]) {
  return ids.map((id) => allTiles.value.find((t) => t.channel.id === id)?.channel.name).filter(Boolean).join(', ') || 'No cameras'
}

async function add() {
  const id = 'v' + Date.now().toString(36)
  try {
    await api.saveView({ id, name: 'New view', tiles: [] })
    await refresh()
    go('config', 'views', id)
  } catch (e) {
    fail(e)
  }
}
</script>

<template>
  <div class="screen">
    <div class="panel">
      <main>
        <div class="group">
          <div class="row two">
            <span class="cut start"><span class="go"><Icon name="grid" /></span></span>
            <span class="grow"><span class="title">All cameras</span><span class="sub">Automatic pages</span></span>
          </div>
          <button v-for="v in store.views" :key="v.id" class="row two" :disabled="!admin" @click="go('config', 'views', v.id)">
            <span class="cut start"><span class="go"><Icon name="views" /></span></span>
            <span class="grow"><span class="title">{{ v.name }}</span><span class="sub">{{ names(v.tiles.map((t) => t.channel)) }}</span></span>
            <span v-if="admin" class="cut end"><span class="go"><Icon name="chevron" /></span></span>
          </button>
        </div>
      </main>
    </div>
    <div class="notch tl"><button class="pill" @click="go()">Done</button></div>
    <div v-if="admin" class="notch tr">
      <button class="pill icon" aria-label="Add view" @click="add"><Icon name="plus" /></button>
    </div>
    <ConfigTabs active="views" />
  </div>
</template>
