<script setup>
import { useId } from 'vue'

defineProps({
  label: { type: String, required: true },
  options: { type: Array, required: true }, // {value, label}
})
const model = defineModel({ type: String, required: true })
const name = useId()
</script>

<template>
  <fieldset class="field">
    <legend>{{ label }}</legend>
    <div class="segments">
      <label v-for="option in options" :key="option.value">
        <input v-model="model" class="visually-hidden" type="radio" :name="name" :value="option.value">
        <span>{{ option.label }}</span>
      </label>
    </div>
    <slot />
  </fieldset>
</template>
