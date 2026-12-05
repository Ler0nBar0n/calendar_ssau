import { useState, useEffect } from 'react';
import type { CampusEvent, EventCategory } from '../types';
import { INPUT_CLASS } from '../constants';
import { api, type BackendUser } from '../api';

interface AdminPageProps {
  events: CampusEvent[];
  adminTitle: string; setAdminTitle: (v: string) => void;
  adminDate: string; setAdminDate: (v: string) => void;
  adminStart: string; setAdminStart: (v: string) => void;
  adminEnd: string; setAdminEnd: (v: string) => void;
  adminLocation: string; setAdminLocation: (v: string) => void;
  adminDesc: string; setAdminDesc: (v: string) => void;
  adminCategory: EventCategory; setAdminCategory: (v: EventCategory) => void;
  handleAdminCreate: (e: React.FormEvent) => void;
  onDocumentGenerated: () => void;
  showToast: (msg: string) => void;
}

export function AdminPage(props: AdminPageProps) {
  const [users, setUsers] = useState<BackendUser[]>([]);
  const [docKind, setDocKind] = useState<'exemption' | 'thanks' | 'memo'>('exemption');
  const [selectedUserId, setSelectedUserId] = useState<string>('');
  const [selectedEventId, setSelectedEventId] = useState<string>('');
  const [memoBody, setMemoBody] = useState('Прошу освободить студентов от учебных занятий в связи с участием в мероприятии.');
  const [generating, setGenerating] = useState(false);

  useEffect(() => {
    api.getUsers()
      .then((list) => {
        const students = list.filter((u) => u.role === 'student');
        setUsers(students);
        if (students[0]) setSelectedUserId(String(students[0].id));
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    if (!selectedEventId && props.events[0]) {
      setSelectedEventId(props.events[0].id);
    }
  }, [props.events, selectedEventId]);

  const handleGenerateDoc = async (e: React.FormEvent) => {
    e.preventDefault();
    setGenerating(true);
    try {
      const doc = await api.generateDocument({
        kind: docKind,
        user_id: docKind !== 'memo' && selectedUserId ? Number(selectedUserId) : undefined,
        event_id: selectedEventId ? Number(selectedEventId) : undefined,
        extra: docKind === 'memo' ? { body: memoBody } : {},
      });
      props.onDocumentGenerated();
      props.showToast(`Документ №${doc.id} сформирован! Скачиваем PDF...`);
      await api.downloadDocument(doc.id, 'pdf', `${doc.kind}_${doc.id}.pdf`);
    } catch (err: any) {
      props.showToast(err.message || 'Ошибка генерации документа');
    } finally {
      setGenerating(false);
    }
  };

  return (
    <div className="flex flex-col gap-6 flex-1">
      <section className="rounded-[25px] border border-[#999999] bg-white p-4 sm:p-8 min-w-0" style={{ boxShadow: '0px 0px 10px #999999' }}>
        <h1 className="text-2xl sm:text-3xl font-bold text-black mb-2 break-words">Админ-панель: Управление мероприятиями</h1>
        <p className="text-gray-600 mb-6">Создание карточек мероприятий в PostgreSQL</p>
        <form onSubmit={props.handleAdminCreate} className="grid grid-cols-1 md:grid-cols-2 gap-4 max-w-3xl">
          <div className="md:col-span-2">
            <label className="block text-sm font-bold mb-1">Название мероприятия *</label>
            <input type="text" required value={props.adminTitle} onChange={(e) => props.setAdminTitle(e.target.value)} placeholder="Например: Форум студенческих инициатив" className={INPUT_CLASS} />
          </div>
          <div>
            <label className="block text-sm font-bold mb-1">Дата проведения</label>
            <div className="relative">
              <input type="date" value={props.adminDate} onChange={(e) => props.setAdminDate(e.target.value)} className={`${INPUT_CLASS} pr-10`} />
              <img src="/Group%2022.svg" alt="Календарь" className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 w-[22px] h-[22px] object-contain" />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-2">
            <div>
              <label className="block text-sm font-bold mb-1">Начало</label>
              <div className="relative">
                <input type="time" value={props.adminStart} onChange={(e) => props.setAdminStart(e.target.value)} className={`${INPUT_CLASS} pr-10`} />
                <img src="/Group%2033.svg" alt="Часы" className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 w-[18px] h-[18px] object-contain" />
              </div>
            </div>
            <div>
              <label className="block text-sm font-bold mb-1">Окончание</label>
              <div className="relative">
                <input type="time" value={props.adminEnd} onChange={(e) => props.setAdminEnd(e.target.value)} className={`${INPUT_CLASS} pr-10`} />
                <img src="/Group%2033.svg" alt="Часы" className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 w-[18px] h-[18px] object-contain" />
              </div>
            </div>
          </div>
          <div>
            <label className="block text-sm font-bold mb-1">Место проведения *</label>
            <input type="text" required value={props.adminLocation} onChange={(e) => props.setAdminLocation(e.target.value)} placeholder="Корпус А, Актовый зал" className={INPUT_CLASS} />
          </div>
          <div>
            <label className="block text-sm font-bold mb-1">Направление</label>
            <select value={props.adminCategory} onChange={(e) => props.setAdminCategory(e.target.value as EventCategory)} className={`${INPUT_CLASS} text-sm sm:text-base pr-8 truncate`}>
              <option value="science">Наука и IT</option>
              <option value="volunteer">Волонтерство</option>
              <option value="culture">Творчество и актив</option>
            </select>
          </div>
          <div className="md:col-span-2">
            <label className="block text-sm font-bold mb-1">Краткое описание</label>
            <textarea rows={3} value={props.adminDesc} onChange={(e) => props.setAdminDesc(e.target.value)} placeholder="Программа, спикеры, условия участия..." className={INPUT_CLASS} />
          </div>
          <div className="md:col-span-2 pt-2">
            <button type="submit" className="w-full sm:w-auto px-6 py-3.5 rounded-[18px] bg-[#0A75EA] text-white font-bold hover:bg-[#0A75EA]/90 transition cursor-pointer">Опубликовать в календаре</button>
          </div>
        </form>
      </section>

      <section className="rounded-[25px] border border-[#999999] bg-white p-4 sm:p-8 min-w-0" style={{ boxShadow: '0px 0px 10px #999999' }}>
        <h2 className="text-2xl font-bold text-black mb-2">Генерация документов (.docx → .pdf)</h2>
        <p className="text-gray-600 mb-6">Заполнение шаблонов с тегами и конвертация в PDF через LibreOffice</p>
        <form onSubmit={handleGenerateDoc} className="grid grid-cols-1 md:grid-cols-2 gap-4 max-w-3xl">
          <div>
            <label className="block text-sm font-bold mb-1">Тип документа</label>
            <select value={docKind} onChange={(e) => setDocKind(e.target.value as any)} className={`${INPUT_CLASS} text-sm sm:text-base pr-8 truncate`}>
              <option value="exemption">Освобождение от учебы</option>
              <option value="thanks">Благодарственное письмо</option>
              <option value="memo">Служебная записка</option>
            </select>

          </div>

          <div>
            <label className="block text-sm font-bold mb-1">Мероприятие</label>
            <select value={selectedEventId} onChange={(e) => setSelectedEventId(e.target.value)} className={`${INPUT_CLASS} text-sm sm:text-base pr-8 truncate`}>
              {props.events.map((ev) => (
                <option key={ev.id} value={ev.id}>{ev.date} — {ev.title}</option>
              ))}
            </select>
          </div>

          {docKind !== 'memo' ? (
            <div className="md:col-span-2">
              <label className="block text-sm font-bold mb-1">Студент (для справки должен быть записан на мероприятие)</label>
              <select value={selectedUserId} onChange={(e) => setSelectedUserId(e.target.value)} className={`${INPUT_CLASS} text-sm sm:text-base pr-8 truncate`}>
                {users.map((u) => (
                  <option key={u.id} value={u.id}>{u.full_name} ({u.group_name || u.email})</option>
                ))}
              </select>
            </div>
          ) : (
            <div className="md:col-span-2">
              <label className="block text-sm font-bold mb-1">Текст служебной записки</label>
              <textarea rows={3} value={memoBody} onChange={(e) => setMemoBody(e.target.value)} className={INPUT_CLASS} />
            </div>
          )}

          <div className="md:col-span-2 pt-2">
            <button
              type="submit"
              disabled={generating}
              className="w-full sm:w-auto px-6 py-3.5 rounded-[18px] bg-[#0A75EA] text-white font-bold hover:bg-[#0A75EA]/90 transition cursor-pointer disabled:opacity-50"
            >
              {generating ? 'Генерация PDF...' : 'Сформировать и скачать .pdf'}
            </button>
          </div>
        </form>
      </section>
    </div>
  );
}