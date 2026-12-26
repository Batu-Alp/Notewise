<script setup>
import { computed, useId } from 'vue'
import { detailName, lang, t } from '../i18n.js'
import { languageOptions } from '../lib/languages.js'
import { state } from '../state.js'
import SegmentedControl from './SegmentedControl.vue'

/** An object with language and detail, which this component changes. */
const options = defineModel({ type: Object, required: true })
const id = useId()
const languages = computed(() => languageOptions(lang.value, options.value.language))
const details = computed(() => (state.settings?.details ?? ['short', 'normal', 'detailed'])
  .map((value) => ({ value, label: detailName(value) })))
</script>

<template>
  <div class="note-options">
    <div class="field">
      <label :for="id">{{ t('option.language') }}</label>
      <select :id="id" v-model="options.language">
        <option v-for="l in languages" :key="l.value" :value="l.value">{{ l.label }}</option>
      </select>
    </div>
    <SegmentedControl v-model="options.detail" :label="t('option.detail')" :options="details">
      <p class="quiet" aria-live="polite">{{ t(`detail.${options.detail}.hint`) }}</p>
    </SegmentedControl>
  </div>
</template>
