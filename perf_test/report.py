"""Сводка реальных результатов полного прогона в README."""
from pathlib import Path
import json, sys
p=Path(sys.argv[1])
rows=[]
for phase in ('post','get'):
    r=json.loads((p/(phase+'.json')).read_text())
    t=r['latency_ms']
    rows.append(f"| {phase.upper()} | {r['requests']} | {r['valid']} | {r['seconds']:.2f} | {r['good_rps']:.2f} | {t['avg']:.2f} | {t['med']:.2f} | {t['p(95)']:.2f} | {t['p(99)']:.2f} |")
f=Path('README.md')
mark='<!-- VM RESULTS -->'
plan=(p/'plan.txt').read_text()
note=('В плане есть последовательное чтение pin. Для проверки гипотезы о стоимости выдачи сопоставьте число обработанных строк с LIMIT 21 и время SELECT с задержкой GET.'
      if 'Seq Scan on pin' in plan else 'Проверьте фактический способ доступа в плане.')
f.write_text(f.read_text().split(mark)[0].rstrip()+'\n\n'+mark+f"""

## Последний полный запуск Compose — [{p.name}](./{p}/times.txt)

Два клиента, по 40 мс паузы после ответа. GET длится 90 секунд. Это ограниченный профиль. RPS включает паузу, длительность HTTP её исключает.

| Метод | Запросы | Валидные | Секунды | Успех/с | Среднее мс | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|---:|
"""+'\n'.join(rows)+f"""

[Стенд]({p}/host.txt) · [Число записей]({p}/count.txt) · [SQL записи]({p}/write.txt) · [SQL чтения]({p}/read.txt) · [План]({p}/plan.txt)

{note}
""")
