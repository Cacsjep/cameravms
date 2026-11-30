<script setup lang="ts">
import { go } from '../router'
import { settings } from '../settings'
import { api } from '../api'
import { fail, store } from '../store'
import ConfigTabs from '../components/ConfigTabs.vue'

const admin = store.role === 'admin'
// Applies to the whole app, so only an admin can change it. It is saved at once.
async function setVerify(on: boolean) {
  if (store.app.verifyHttps === on) return
  store.app.verifyHttps = on
  await api.saveSettings({ ...store.app }).catch((e) => {
    store.app.verifyHttps = !on
    fail(e)
  })
}
import Icon from '../components/Icon.vue'
</script>

<template>
  <div class="screen">
    <div class="panel">
      <main>
        <div class="group">
          <div class="row two">
            <span class="cut start"><span class="go"><Icon name="theme" /></span></span>
            <span class="grow"><span class="title">Theme</span><span class="sub">Colours of this app in this browser</span></span>
            <span class="pocket">
              <span class="seg mini" role="group" aria-label="Theme">
                <button :class="{ on: settings.theme === 'dark' }" @click="settings.theme = 'dark'">Dark</button>
                <button :class="{ on: settings.theme === 'light' }" @click="settings.theme = 'light'">Light</button>
              </span>
            </span>
          </div>
          <div class="row two">
            <span class="cut start"><span class="go"><Icon name="aspect" /></span></span>
            <span class="grow"><span class="title">Video in panes</span><span class="sub">Show the whole picture, or crop it to fill its pane</span></span>
            <span class="pocket">
              <span class="seg mini" role="group" aria-label="Video in panes">
                <button :class="{ on: settings.fit === 'fit' }" @click="settings.fit = 'fit'">Keep aspect ratio</button>
                <button :class="{ on: settings.fit === 'fill' }" @click="settings.fit = 'fill'">Fill pane</button>
              </span>
            </span>
          </div>
          <div class="row two">
            <span class="cut start"><span class="go"><Icon name="info" /></span></span>
            <span class="grow"><span class="title">Video diagnostics</span><span class="sub">Resolution, frame rate, codec and bitrate over every video</span></span>
            <span class="pocket">
              <span class="seg mini" role="group" aria-label="Video diagnostics">
                <button :class="{ on: settings.diagnostics }" @click="settings.diagnostics = true">On</button>
                <button :class="{ on: !settings.diagnostics }" @click="settings.diagnostics = false">Off</button>
              </span>
            </span>
          </div>
          <div class="row two">
            <span class="cut start"><span class="go"><Icon name="lock" /></span></span>
            <span class="grow"><span class="title">Verify HTTPS</span><span class="sub">Only connect to cameras with a trusted certificate</span></span>
            <span class="pocket">
              <span class="seg mini" role="group" aria-label="Verify HTTPS">
                <button :class="{ on: store.app.verifyHttps }" :disabled="!admin" @click="setVerify(true)">On</button>
                <button :class="{ on: !store.app.verifyHttps }" :disabled="!admin" @click="setVerify(false)">Off</button>
              </span>
            </span>
          </div>
        </div>
      </main>
    </div>
    <div class="notch tl"><button class="pill" @click="go()">Done</button></div>
    <ConfigTabs active="general" />
  </div>
</template>
