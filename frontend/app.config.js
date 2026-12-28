const CFG = {
  startYear: 1900,
  endYear: 2030,
  colors: ['#6aa9ff', '#4cd495', '#e8b86d', '#f07b82', '#c792ea', '#7ec8ff', '#f78fb3', '#56d364'],
  eventColors: {
    war: 'rgba(240, 123, 130, 0.11)',
    census: 'rgba(106, 169, 255, 0.11)',
    era: 'rgba(232, 184, 109, 0.08)'
  },
  minZoneWidth: 8,
  pxPerYear: 18,
  laneHeight: 58,
  personRadius: 5,
  eventSize: 4.5
};

const MONTHS_SHORT = ['янв', 'фев', 'мар', 'апр', 'май', 'июн', 'июл', 'авг', 'сен', 'окт', 'ноя', 'дек'];
const MONTHS_FULL = ['январь', 'февраль', 'март', 'апрель', 'май', 'июнь', 'июль', 'август', 'сентябрь', 'октябрь', 'ноябрь', 'декабрь'];

function formatYearMonth(value) {
  const totalMonths = Math.floor(value * 12 + 0.000001);
  const y = Math.floor(totalMonths / 12);
  const m = ((totalMonths % 12) + 12) % 12;
  return MONTHS_FULL[m] + ' ' + y;
}

const state = {
  view: 'graph',
  scale: 1,
  offsetX: 0,
  offsetY: 0,
  initializedX: false,
  isDragging: false,
  hoverItem: null,
  selectedItem: null,
  selectedId: null,
  selectedType: null,
  selectedLayerUid: null,
  groupFilter: null,
  datasets: {},
  allItems: []
};

