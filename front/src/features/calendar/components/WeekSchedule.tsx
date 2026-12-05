import { format} from 'date-fns';
import type { CampusEvent } from '../../../types';
import { getDayStatusColor } from '../../../utils/dateUtils';

interface WeekScheduleProps {
  currentWeekDays: Date[];
  events: CampusEvent[];
  selectedDate: Date;
  setSelectedDate: (date: Date) => void;
  setSelectedEventModal: (ev: CampusEvent) => void;
}

export function WeekSchedule({ currentWeekDays, events, setSelectedDate, setSelectedEventModal }: WeekScheduleProps) {
  const shortDayNames = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];

  return (
    <section className="rounded-[25px] border border-[#999999] bg-white overflow-hidden flex flex-col" style={{ boxShadow: '0px 0px 10px #999999', minHeight: '400px' }}>
      <div className="grid grid-cols-7 flex-1 divide-x divide-[#D9D9D9] pt-2.5">
        {currentWeekDays.map((day, idx) => {
          const dayStr = format(day, 'yyyy-MM-dd');
          const dayItems = events.filter((e) => e.date === dayStr).sort((a, b) => a.startTime.localeCompare(b.startTime));
          const badgeColor = getDayStatusColor(day, events);
          const isFirstCol = idx === 0;
          const isLastCol = idx === 6;

          return (
            <div key={dayStr} className="flex flex-col min-w-0">
             <div
                onClick={() => setSelectedDate(day)}
                className={`min-h-[68px] md:h-[65px] bg-[#0A75EA] px-1 md:px-3.5 py-1.5 md:py-2 flex flex-col md:flex-row items-center justify-center md:justify-between gap-1 md:gap-2 cursor-pointer transition-opacity hover:opacity-90 ${
                  isFirstCol ? 'ml-1.5 md:ml-2.5 rounded-l-[20px] md:rounded-l-[25px]' : ''
                } ${isLastCol ? 'mr-1.5 md:mr-2.5 rounded-r-[20px] md:rounded-r-[25px]' : ''}`}
              >
                <span className="text-white text-sm md:text-[24px] font-normal leading-none">{shortDayNames[idx]}</span>
                <span
                  className="w-7 h-7 md:w-[45px] md:h-[45px] rounded-full text-white font-bold text-xs md:text-[24px] flex items-center justify-center shrink-0"
                  style={{ backgroundColor: badgeColor }}
                >
                  {format(day, 'd')}
                </span>
              </div>


            <div className="p-1 md:p-3 flex flex-col gap-1.5 md:gap-2.5 overflow-y-auto max-h-[315px]">
              {dayItems.map((item) => (
                <button
                  key={item.id}
                  onClick={() => { setSelectedDate(day); setSelectedEventModal(item); }}
                  className="text-left group hover:bg-blue-50 px-1 md:px-2.5 py-1 md:py-2 rounded-lg md:rounded-xl transition cursor-pointer min-w-0"
                >
                  <div className="text-[11px] md:text-[17px] font-bold text-black group-hover:text-[#0A75EA] leading-tight break-words">{item.title}</div>
                  <div className="text-[10px] md:text-[14px] text-gray-600 leading-tight mt-0.5">{item.startTime}{item.endTime ? `–${item.endTime}` : ''}</div>
                  </button>
                ))}
            </div>
          </div>
          );
        })}
      </div>
    </section>
  );
}