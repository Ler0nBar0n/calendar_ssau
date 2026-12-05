import { useState, useMemo, useEffect, useCallback } from 'react';
import { format, startOfMonth, endOfMonth, startOfWeek, endOfWeek, eachDayOfInterval, parseISO } from 'date-fns';
import { ru } from 'date-fns/locale';
import type { CampusEvent, PersonalTask, EventCategory, ActiveTab } from './types';
import { api, setToken, type BackendUser, type BackendDocument } from './api';

import { Sidebar } from './components/Sidebar';
import { Toast } from './components/Toast';
import { EventModal } from './features/calendar/components/EventModal';
import { CalendarPage } from './pages/CalendarPage';
import { AfishaPage } from './pages/AfishaPage';
import { DocumentsPage } from './pages/DocumentsPage';
import { PersonalPage } from './pages/PersonalPage';
import { AdminPage } from './pages/AdminPage';
import { ProfilePage } from './pages/ProfilePage';
import { INPUT_CLASS } from './constants';

export function App() {
  const [user, setUser] = useState<BackendUser | null>(null);
  const [authLoading, setAuthLoading] = useState(true);
  const [isRegisterMode, setIsRegisterMode] = useState(false);
  const [loginEmail, setLoginEmail] = useState('student1@calendar.local');
  const [loginPassword, setLoginPassword] = useState('Passw0rd123');
  const [regFullName, setRegFullName] = useState('');
  const [regGroupName, setRegGroupName] = useState('');
  const [authError, setAuthError] = useState<string | null>(null);


  const [selectedDate, setSelectedDate] = useState<Date>(() => new Date(2026, 10, 12));
  const [currentMonth, setCurrentMonth] = useState<Date>(() => new Date(2026, 10, 1));
  const [activeTab, setActiveTab] = useState<ActiveTab>('calendar');
  const [events, setEvents] = useState<CampusEvent[]>([]);
  const [documents, setDocuments] = useState<BackendDocument[]>([]);
  const [selectedEventModal, setSelectedEventModal] = useState<CampusEvent | null>(null);
  const [toastMessage, setToastMessage] = useState<string | null>(null);

  const [personalTasks, setPersonalTasks] = useState<PersonalTask[]>([]);
  const [newTaskTitle, setNewTaskTitle] = useState('');
  const [newTaskTime, setNewTaskTime] = useState('16:00');

  const [adminTitle, setAdminTitle] = useState('');
  const [adminDate, setAdminDate] = useState(() => format(new Date(), 'yyyy-MM-dd'));
  const [adminStart, setAdminStart] = useState('14:00');
  const [adminEnd, setAdminEnd] = useState('15:30');
  const [adminLocation, setAdminLocation] = useState('');
  const [adminDesc, setAdminDesc] = useState('');
  const [adminCategory, setAdminCategory] = useState<EventCategory>('science');

  const showToast = useCallback((msg: string) => {
    setToastMessage(msg);
    setTimeout(() => setToastMessage(null), 3500);
  }, []);

  const loadData = useCallback(async (currentUser: BackendUser, monthDate: Date) => {
    try {
      const evs = await api.getEvents(currentUser.role);
      setEvents(evs);

      if (currentUser.role === 'student') {
        const [plans, docs] = await Promise.all([
          api.getMonthPlans(monthDate.getFullYear(), monthDate.getMonth() + 1),
          api.getMyDocuments(),
        ]);
        setPersonalTasks(plans);
        setDocuments(docs);
      } else {
        const docs = await api.getAllDocuments();
        setDocuments(docs);
      }
    } catch (e: any) {
      showToast(e.message || 'Ошибка загрузки данных');
    }
  }, [showToast]);

  useEffect(() => {
    api.getMe()
      .then((u) => {
        setUser(u);
        return loadData(u, currentMonth);
      })
      .catch(() => {
        setToken(null);
      })
      .finally(() => setAuthLoading(false));
  }, []);

  useEffect(() => {
    if (user && user.role === 'student') {
      api.getMonthPlans(currentMonth.getFullYear(), currentMonth.getMonth() + 1)
        .then(setPersonalTasks)
        .catch(() => {});
    }
  }, [user, currentMonth]);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setAuthError(null);
    try {
      const res = await api.login(loginEmail, loginPassword);
      setUser(res.user);
      setActiveTab('calendar');
      await loadData(res.user, currentMonth);
      showToast(`Добро пожаловать, ${res.user.full_name}!`);
    } catch (err: any) {
      setAuthError(err.message || 'Ошибка входа');
    }
  };

  const handleRegister = async (e: React.FormEvent) => {
  e.preventDefault();
  setAuthError(null);
  try {
    await api.register(loginEmail, loginPassword, regFullName, regGroupName);
    const res = await api.login(loginEmail, loginPassword);
    setUser(res.user);
    setActiveTab('calendar');
    await loadData(res.user, currentMonth);
    showToast(`Аккаунт создан! Добро пожаловать, ${res.user.full_name}!`);
  } catch (err: any) {
    setAuthError(err.message || 'Ошибка регистрации');
  }
};

  const quickLogin = async (email: string) => {
    setLoginEmail(email);
    setLoginPassword('Passw0rd123');
    setAuthError(null);
    try {
      const res = await api.login(email, 'Passw0rd123');
      setUser(res.user);
      setActiveTab('calendar');
      await loadData(res.user, currentMonth);
      showToast(`Вход выполнен: ${res.user.full_name}`);
    } catch (err: any) {
      setAuthError(err.message || 'Ошибка входа');
    }
  };

  const handleLogout = () => {
    setToken(null);
    setUser(null);
    setEvents([]);
    setPersonalTasks([]);
    setDocuments([]);
  };

  const monthDays = useMemo(() => {
    const monthStart = startOfMonth(currentMonth);
    const monthEnd = endOfMonth(monthStart);
    const startDate = startOfWeek(monthStart, { weekStartsOn: 1 });
    const endDate = endOfWeek(monthEnd, { weekStartsOn: 1 });
    return eachDayOfInterval({ start: startDate, end: endDate });
  }, [currentMonth]);

  const currentWeekDays = useMemo(() => {
    const start = startOfWeek(selectedDate, { weekStartsOn: 1 });
    const end = endOfWeek(selectedDate, { weekStartsOn: 1 });
    return eachDayOfInterval({ start, end });
  }, [selectedDate]);

  const selectedDateStr = format(selectedDate, 'yyyy-MM-dd');

  const dayEvents = useMemo(() => {
    return events
      .filter((e) => e.date === selectedDateStr)
      .sort((a, b) => a.startTime.localeCompare(b.startTime));
  }, [events, selectedDateStr]);

  const toggleRegistration = async (eventId: string) => {
    if (!user || user.role !== 'student') {
      showToast('Записываться на мероприятия могут только студенты');
      return;
    }
    const target = events.find((e) => e.id === eventId);
    if (!target) return;

    try {
      if (target.isRegistered) {
        await api.unregisterFromEvent(eventId);
        showToast(`Запись на «${target.title}» отменена.`);
      } else {
        await api.registerForEvent(eventId);
        showToast(`Вы записаны на «${target.title}».`);
      }
      await loadData(user, currentMonth);
      setSelectedEventModal((prev) =>
        prev && prev.id === eventId ? { ...prev, isRegistered: !target.isRegistered } : prev
      );
    } catch (err: any) {
      showToast(err.message || 'Не удалось изменить запись');
    }
  };

  const handleDownloadPdf = async (ev: CampusEvent) => {
    const doc = documents.find((d) => String(d.event_id) === ev.id);
    if (!doc) {
      showToast('Справка по этому мероприятию ещё не сформирована администратором');
      return;
    }
    try {
      await api.downloadDocument(doc.id, 'pdf', `${doc.kind}_${ev.date}.pdf`);
      showToast(`Скачан файл ${doc.kind}_${ev.date}.pdf`);
    } catch (err: any) {
      showToast(err.message);
    }
  };

  const handleAdminCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!adminTitle.trim() || !adminLocation.trim() || !user) return;
    try {
      await api.createEvent({
        title: adminTitle,
        date: adminDate,
        startTime: adminStart,
        endTime: adminEnd,
        location: adminLocation,
        description: adminDesc || 'Мероприятие студенческого актива',
        category: adminCategory,
      });
      setAdminTitle('');
      setAdminLocation('');
      setAdminDesc('');
      const parsed = parseISO(adminDate);
      setSelectedDate(parsed);
      setCurrentMonth(new Date(parsed.getFullYear(), parsed.getMonth(), 1));
      await loadData(user, parsed);
      setActiveTab('calendar');
      showToast('Мероприятие опубликовано в БД!');
    } catch (err: any) {
      showToast(err.message || 'Ошибка создания мероприятия');
    }
  };

  const handleAddPersonalTask = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newTaskTitle.trim() || !user) return;
    try {
      const created = await api.createPlan(selectedDateStr, newTaskTime, newTaskTitle);
      setPersonalTasks((prev) => [...prev, created]);
      setNewTaskTitle('');
      showToast('Личная задача сохранена');
    } catch (err: any) {
      showToast(err.message || 'Ошибка добавления задачи');
    }
  };

  const handleRemovePersonalTask = async (id: string) => {
    try {
      await api.deletePlan(id);
      setPersonalTasks((prev) => prev.filter((t) => t.id !== id));
      showToast('Задача удалена');
    } catch (err: any) {
      showToast(err.message || 'Ошибка удаления');
    }
  };

  const formattedMonthTitle = useMemo(() => {
    const raw = format(currentMonth, 'LLLL yyyy', { locale: ru });
    return raw.charAt(0).toUpperCase() + raw.slice(1);
  }, [currentMonth]);

  const formattedSelectedDayTitle = useMemo(() => {
    const weekday = format(selectedDate, 'EEEE', { locale: ru });
    const dayAndMonth = format(selectedDate, 'd MMMM', { locale: ru });
    return `${weekday.charAt(0).toUpperCase() + weekday.slice(1)}, ${dayAndMonth}`;
  }, [selectedDate]);

  if (authLoading) {
    return <div className="min-h-screen flex items-center justify-center text-lg font-bold">Загрузка...</div>;
  }

  if (!user) {
  return (
    <div className="min-h-screen bg-[#F5F7FA] flex items-center justify-center p-4">
      <div className="w-full max-w-md rounded-[25px] border border-[#999999] bg-white p-6 sm:p-8" style={{ boxShadow: '0px 0px 10px #999999' }}>
        <h1 className="text-2xl font-bold text-black mb-1">Календарь мероприятий</h1>
        <p className="text-sm text-gray-600 mb-5">
          {isRegisterMode ? 'Регистрация нового студента' : 'Вход в корпоративную платформу'}
        </p>

        <div className="grid grid-cols-2 gap-2 p-1 rounded-2xl bg-gray-100 mb-5">
          <button
            type="button"
            onClick={() => { setIsRegisterMode(false); setAuthError(null); }}
            className={`py-2 rounded-xl text-sm font-bold transition cursor-pointer ${!isRegisterMode ? 'bg-white text-[#0A75EA] shadow-sm' : 'text-gray-600 hover:text-black'}`}
          >
            Вход
          </button>
          <button
            type="button"
            onClick={() => { setIsRegisterMode(true); setLoginEmail(''); setLoginPassword(''); setAuthError(null); }}
            className={`py-2 rounded-xl text-sm font-bold transition cursor-pointer ${isRegisterMode ? 'bg-white text-[#0A75EA] shadow-sm' : 'text-gray-600 hover:text-black'}`}
          >
            Регистрация
          </button>
        </div>

        <form onSubmit={isRegisterMode ? handleRegister : handleLogin} className="flex flex-col gap-4">
          {isRegisterMode && (
            <>
              <div>
                <label className="block text-sm font-bold mb-1">ФИО *</label>
                <input type="text" required placeholder="Иванов Иван Иванович" value={regFullName} onChange={(e) => setRegFullName(e.target.value)} className={INPUT_CLASS} />
              </div>
              <div>
                <label className="block text-sm font-bold mb-1">Учебная группа</label>
                <input type="text" placeholder="Например: 6101-010302D" value={regGroupName} onChange={(e) => setRegGroupName(e.target.value)} className={INPUT_CLASS} />
              </div>
            </>
          )}
          <div>
            <label className="block text-sm font-bold mb-1">Email *</label>
            <input type="email" required placeholder="student@ssau.ru" value={loginEmail} onChange={(e) => setLoginEmail(e.target.value)} className={INPUT_CLASS} />
          </div>
          <div>
            <label className="block text-sm font-bold mb-1">Пароль * {isRegisterMode && <span className="text-xs font-normal text-gray-500">(от 8 символов)</span>}</label>
            <input type="password" required minLength={isRegisterMode ? 8 : undefined} value={loginPassword} onChange={(e) => setLoginPassword(e.target.value)} className={INPUT_CLASS} />
          </div>
          {authError && <div className="text-sm text-red-600 font-semibold">{authError}</div>}
          <button type="submit" className="w-full py-3 rounded-[16px] bg-[#0A75EA] text-white font-bold hover:bg-[#0A75EA]/90 transition cursor-pointer">
            {isRegisterMode ? 'Зарегистрироваться' : 'Войти'}
          </button>
        </form>

          <div className="mt-6 pt-5 border-t border-gray-200">
            <p className="text-xs font-bold text-gray-500 uppercase mb-3">Быстрый вход (тестовые роли):</p>
            <div className="flex flex-col gap-2">
              <button onClick={() => quickLogin('student1@calendar.local')} className="px-4 py-2 rounded-xl bg-blue-50 text-[#0A75EA] text-sm font-bold hover:bg-blue-100 text-left cursor-pointer">
                Студент (student1@calendar.local)
              </button>
              <button onClick={() => quickLogin('organizer@calendar.local')} className="px-4 py-2 rounded-xl bg-amber-50 text-amber-800 text-sm font-bold hover:bg-amber-100 text-left cursor-pointer">
                Организатор (organizer@calendar.local)
              </button>
              <button onClick={() => quickLogin('admin@calendar.local')} className="px-4 py-2 rounded-xl bg-purple-50 text-purple-800 text-sm font-bold hover:bg-purple-100 text-left cursor-pointer">
                Администратор (admin@calendar.local)
              </button>
            </div>
          </div>
        </div>
      </div>
    );
  }

  const uiRole: 'student' | 'admin' = user.role === 'admin' || user.role === 'organizer' ? 'admin' : 'student';

  return (
    <div className="min-h-screen w-full bg-[#FFFFFF] px-3 pt-4 pb-24 md:pl-[124px] md:pr-5 md:py-5 overflow-x-hidden">
      <div className="w-full max-w-[1400px] mx-auto">
        <Sidebar activeTab={activeTab} setActiveTab={setActiveTab} role={uiRole} />

        <main className="w-full flex-1 flex flex-col gap-5 min-w-0 max-w-full">
          {activeTab === 'calendar' && (
            <CalendarPage
              currentMonth={currentMonth} setCurrentMonth={setCurrentMonth} monthDays={monthDays}
              selectedDate={selectedDate} setSelectedDate={setSelectedDate} events={events}
              formattedMonthTitle={formattedMonthTitle} formattedSelectedDayTitle={formattedSelectedDayTitle}
              dayEvents={dayEvents} currentWeekDays={currentWeekDays} setSelectedEventModal={setSelectedEventModal}
            />
          )}

          {activeTab === 'afisha' && <AfishaPage events={events} toggleRegistration={toggleRegistration} />}

          {activeTab === 'documents' && (
            <DocumentsPage
              events={events}
              documents={documents}
              handleDownloadPdf={handleDownloadPdf}
              onDownloadDirect={(doc, fmt) => api.downloadDocument(doc.id, fmt, `${doc.kind}_${doc.id}.${fmt}`)}
            />
          )}

          {activeTab === 'personal' && (
            <PersonalPage
              personalTasks={personalTasks}
              selectedDateStr={selectedDateStr}
              newTaskTitle={newTaskTitle} setNewTaskTitle={setNewTaskTitle}
              newTaskTime={newTaskTime} setNewTaskTime={setNewTaskTime}
              handleAddPersonalTask={handleAddPersonalTask}
              handleRemovePersonalTask={handleRemovePersonalTask}
            />
          )}

          {activeTab === 'admin' && uiRole === 'admin' && (
            <AdminPage
              events={events}
              adminTitle={adminTitle} setAdminTitle={setAdminTitle} adminDate={adminDate} setAdminDate={setAdminDate}
              adminStart={adminStart} setAdminStart={setAdminStart} adminEnd={adminEnd} setAdminEnd={setAdminEnd}
              adminLocation={adminLocation} setAdminLocation={setAdminLocation} adminDesc={adminDesc} setAdminDesc={setAdminDesc}
              adminCategory={adminCategory} setAdminCategory={setAdminCategory} handleAdminCreate={handleAdminCreate}
              onDocumentGenerated={() => loadData(user, currentMonth)}
              showToast={showToast}
            />
          )}

          {activeTab === 'profile' && (
            <ProfilePage user={user} onLogout={handleLogout} />
          )}
        </main>
      </div>

      {selectedEventModal && (
        <EventModal event={selectedEventModal} onClose={() => setSelectedEventModal(null)} onToggleRegistration={toggleRegistration} onDownloadPdf={handleDownloadPdf} />
      )}

      <Toast message={toastMessage} />
    </div>
  );
}

export default App;