<script setup>
import { computed, ref } from 'vue'
import { lang, setLang, t } from '../i18n.js'
import { usd } from '../lib/format.js'
import { defaults, theme, THEMES } from '../settings.js'
import { state } from '../state.js'
import AppIcon from './AppIcon.vue'
import NoteOptions from './NoteOptions.vue'
import SegmentedControl from './SegmentedControl.vue'

const dialog = ref(null)
defineExpose({ open: () => dialog.value.showModal() })

const themes = computed(() => THEMES.map((value) => ({ value, label: t(`theme.${value}`) })))
const spending = computed(() => {
  const { cost_usd: cost, limit_usd: limit } = state.usage
  return {
    cost, limit,
    text: limit ? t('settings.ofLimit', { cost: usd(cost, lang.value), limit: usd(limit, lang.value) }) : usd(cost, lang.value),
  }
})

// The dialog has no padding of its own, so a click on it is on the backdrop.
const onClick = (event) => {
  if (event.target === dialog.value) dialog.value.close()
}
</script>

<template>
  <dialog ref="dialog" class="settings" aria-labelledby="settings-title" @click="onClick">
    <div class="sheet">
      <div class="sheet-head">
        <h2 id="settings-title">{{ t('settings.title') }}</h2>
        <button class="icon" type="button" :aria-label="t('app.close')" @click="dialog.close()"><AppIcon name="close" /></button>
      </div>

      <section>
        <h3>{{ t('settings.look') }}</h3>
        <div class="note-options">
          <div class="field">
            <label for="app-language">{{ t('settings.language') }}</label>
            <select id="app-language" :value="lang" @change="setLang($event.target.value)">
              <option value="tr" lang="tr">Türkçe</option>
              <option value="en" lang="en">English</option>
            </select>
          </div>
          <SegmentedControl v-model="theme" :label="t('settings.theme')" :options="themes" />
        </div>
      </section>

      <section>
        <h3>{{ t('settings.notes') }}</h3>
        <p class="quiet">{{ t('settings.notesHint') }}</p>
        <NoteOptions :model-value="defaults" />
      </section>

      <section v-if="state.usage">
        <h3>{{ t('settings.usage') }}</h3>
        <p class="spending">{{ spending.text }}</p>
        <template v-if="spending.limit">
          <progress :value="Math.min(spending.cost, spending.limit)" :max="spending.limit" :aria-label="t('settings.usage')"></progress>
          <p class="quiet">{{ t('settings.usageHint') }}</p>
        </template>
      </section>

      <div class="actions">
        <button class="primary" type="button" @click="dialog.close()">{{ t('settings.done') }}</button>
      </div>
    </div>
  </dialog>
</template>
