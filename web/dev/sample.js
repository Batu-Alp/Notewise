// Sample data for the mock API. All texts are made up.

const link = (id, seconds) => `https://www.youtube.com/watch?v=${id}&t=${seconds}s`
const at = (id, clock) => {
  const seconds = clock.split(':').reduce((sum, part) => sum * 60 + Number(part), 0)
  return `[${clock}](${link(id, seconds)})`
}

const Q = 'mockQueue01'
const queue = `# Kuyruklar neden dolar?

**Kaynak:** [Örnek Kanal](https://www.youtube.com/watch?v=${Q}) (18:24)  
**Transcript:** human subtitles (tr)

## Özet

Video, bir worker'ın yetişemediği durumda queue'nun nasıl büyüdüğünü ve bunun kullanıcıya gecikme olarak nasıl yansıdığını anlatıyor. Ana sonuç: queue bir kapasite sorununu çözmez, yalnızca erteler.

## Queue ne işe yarar? (${at(Q, '0:42')})

Konuşmacı queue'yu bir restoranın sipariş askısına benzetiyor. Garson siparişi asar ve hemen bir sonraki masaya geçer; mutfak kendi hızında çalışır.

- İstek ile işin yapılması birbirinden ayrılır, bu yüzden API hızlı cevap verir.
- Kısa süreli yoğunluk eritilir. Saniyede 200 istek gelip 150'si işlenebiliyorsa fark queue'da birikir. ${at(Q, '2:15')}
- Yoğunluk geçmezse queue sonsuza kadar büyür.

Note: Backpressure, alıcının gönderene yavaşlamasını söylemesidir.

## Worker sayısını artırmak (${at(Q, '5:30')})

Daha fazla worker her zaman çözüm değil. Hepsi aynı database'e yazıyorsa darboğaz oraya taşınır.

| Yöntem | Ne zaman işe yarar | Bedeli | Konuşmacının önerisi |
|---|---|---|---|
| Worker eklemek | İş CPU'ya bağlıysa | Daha fazla makine | Önce ölç |
| Batch işlemek | Çok sayıda küçük yazma varsa | Tek işin gecikmesi artar | 100'lük gruplarla başla |
| İstekleri reddetmek | Kapasite gerçekten dolduysa | Kullanıcı hata görür | Net bir hata mesajı ver |

### Hangi metriğe bakmalı? (${at(Q, '9:08')})

Queue uzunluğu tek başına yanıltıcıdır. En eski işin yaşı daha çok şey söyler, çünkü kullanıcının ne kadar beklediğini gösterir.

\`\`\`sql
SELECT now() - min(created_at) AS oldest_job_age FROM jobs WHERE status = 'queued' AND attempts < 5 AND queue_name = 'emails';
\`\`\`

## Retry ve idempotency (${at(Q, '13:50')})

1. İşe bir \`idempotency_key\` ver.
2. Worker, işi yapmadan önce bu key'in daha önce işlenip işlenmediğine bakar.
3. Hata olursa bekleme süresini her denemede ikiye katla.

## Anahtar terimler

- **Dead letter queue**: defalarca hata veren işlerin ayrıldığı yer
- **Idempotency**: aynı işin iki kez çalışmasının sonucu değiştirmemesi

## Denenecekler

- Kendi projendeki en eski işin yaşını ölç ve bir grafiğe koy.
`

const local = `# Sprint review recording

**Source:** sprint-review.mp4 (41:07)  
**Transcript:** whisper (en)

## Summary

The team shows the new import screen and agrees to release it to a small group first.

## Import screen (3:43)

The import now checks every row before it writes anything. A file with one bad row used to leave half of the data behind. (5:10)

## Release plan (27:30)

- Ten users get it on Monday.
- The old screen stays for two weeks.

## Key terms

- **Dry run**: checking everything without saving
`

const hostile = `# <img src=x onerror=alert(1)> Unsafe input

<script>document.title = 'attacked'</script>

## Links

- [javascript](javascript:alert(1))
- [data](data:text/html;base64,PHNjcmlwdD4=)
- [http](http://example.com/)
- [https](https://example.com/)
- ![image](https://example.com/tracker.png)
- <b onclick="alert(1)">bold</b>
`

const note = (fields) => ({
  source: 'youtube', channel: '', duration: 0, language: 'tr', detail: 'normal',
  transcript: 'whisper', model: 'claude-haiku-5-5', input_tokens: 0, output_tokens: 0, cost_usd: 0,
  url: fields.source === 'file' ? '' : `https://www.youtube.com/watch?v=${fields.video_id}`,
  path: `data\\notes\\notes-${fields.id}.md`, ...fields,
})

export const queueMarkdown = queue

export const sampleNotes = () => [
  note({ id: 4, video_id: 'mockUnsafe1', title: '<img src=x onerror=alert(1)> Unsafe input', channel: 'Test', language: 'en',
    created_at: '2026-12-24T18:20:00Z', markdown: hostile }),
  note({ id: 3, video_id: Q, title: 'Kuyruklar neden dolar?', channel: 'Örnek Kanal', duration: 1104,
    transcript: 'human subtitles', input_tokens: 8342, output_tokens: 3664, cost_usd: 0.0027,
    path: 'data\\notes\\notes-kuyruklar-neden-dolar.tr.normal.md', created_at: '2026-12-23T09:03:00Z', markdown: queue }),
  note({ id: 2, video_id: 'file-0123456789abcdef', source: 'file', title: 'Sprint review recording', duration: 2467,
    language: 'en', detail: 'short', input_tokens: 15210, output_tokens: 1180, cost_usd: 0.0021,
    created_at: '2026-12-20T14:30:00Z', markdown: local }),
  note({ id: 1, video_id: 'mockOldNote', title: 'API tasarımında ışık hızı: İstanbul buluşmasından uzun başlıklı bir konuşma', channel: 'Örnek Buluşma',
    transcript: '', model: '', created_at: '2026-11-02T10:00:00Z',
    markdown: '# API tasarımında ışık hızı\n\n## Özet\n\nVeritabanından önce oluşturulmuş bir not.\n' }),
]

const job = (fields) => ({
  source: 'youtube', video_id: 'mockJob0000', title: '', language: 'tr', detail: 'normal',
  status: 'done', stage: '', percent: null, error: '', note_id: null,
  created_at: '2026-12-23T09:00:00Z', started_at: '2026-12-23T09:00:01Z', finished_at: '2026-12-23T09:03:00Z',
  input: 'https://youtu.be/mockJob0000', ...fields,
})

export const sampleJobs = () => [
  job({ id: 6, video_id: 'mockPrivate', input: 'https://youtu.be/mockPrivate', status: 'failed', error: 'yt-dlp: this video is private' }),
  job({ id: 5, title: 'Uzun bir ders kaydı', video_id: 'mockLesson1', status: 'interrupted' }),
  job({ id: 4, source: 'file', input: 'demo.mkv', video_id: 'file-aaaaaaaaaaaaaaaa', status: 'cancelled' }),
  job({ id: 3, title: 'Kuyruklar neden dolar?', video_id: Q, note_id: 3 }),
  job({ id: 2, title: 'Silinmiş bir not', video_id: 'mockDeleted' }),
  job({ id: 1, title: 'Sprint review recording', source: 'file', input: 'sprint-review.mp4', video_id: 'file-0123456789abcdef', language: 'en', detail: 'short', note_id: 2 }),
]
